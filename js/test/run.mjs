// Tests easyfs.js: builds js/test/main.go with the installed Go (GOOS=js GOARCH=wasm)
// and runs it in a browser-like context that has no Node fs or process, so every
// file operation goes through easyfs.js. Then tests the page API.
//
// Run from anywhere: node js/test/run.mjs
import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import vm from "node:vm";
import assert from "node:assert/strict";

const here = new URL(".", import.meta.url).pathname;
const easyfsSource = readFileSync(join(here, "../easyfs.js"), "utf8");

const goroot = execFileSync("go", ["env", "GOROOT"], { encoding: "utf8" }).trim();
const goVersion = execFileSync("go", ["env", "GOVERSION"], { encoding: "utf8" }).trim();
const execJS = [join(goroot, "lib/wasm/wasm_exec.js"), join(goroot, "misc/wasm/wasm_exec.js")].find(existsSync);
const wasmExecSource = readFileSync(execJS, "utf8");

const work = mkdtempSync(join(tmpdir(), "easyfs-test-"));
const wasmPath = join(work, "test.wasm");
execFileSync("go", ["build", "-o", wasmPath, "."], { cwd: here, env: { ...process.env, GOOS: "js", GOARCH: "wasm" }, stdio: "inherit" });
const wasm = readFileSync(wasmPath);
rmSync(work, { recursive: true });

let failures = 0;
function report(name, fn) {
	return Promise.resolve().then(fn).then(
		() => console.log("ok  ", name),
		(e) => { failures++; console.log("FAIL", name + ":", e.message); },
	);
}

// A fresh global with only what a browser page has.
function newPage(scripts) {
	const page = vm.createContext({ console, TextEncoder, TextDecoder, performance, crypto: globalThis.crypto, WebAssembly, setTimeout, clearTimeout, Date });
	page.globalThis = page;
	for (const s of scripts) vm.runInContext(s, page);
	return page;
}

async function runGo(page) {
	let output = "";
	page.easyfs.onOutput = (text) => { output += text; };
	const go = new page.Go();
	const { instance } = await WebAssembly.instantiate(wasm, go.importObject);
	await go.run(instance);
	return output;
}

console.log(`Testing easyfs.js with ${goVersion} (${execJS})\n`);

for (const [order, scripts] of [["easyfs.js before wasm_exec.js", [easyfsSource, wasmExecSource]], ["easyfs.js after wasm_exec.js", [wasmExecSource, easyfsSource]]]) {
	await report(`Go's os package, ${order}`, async () => {
		const page = newPage(scripts);
		page.easyfs.writeFile("/home/src/hello/main.go", 'package main\n\nimport "fmt"\n\nfunc main() { fmt.Println("hi") }\n');
		const out = await runGo(page);
		const fails = out.split("\n").filter(l => l.startsWith("FAIL"));
		assert.deepEqual(fails, [], fails.join("; "));
		assert.match(out, /^ok +read a file the page preloaded$/m);
		assert.match(out, /^\d+ passed, 0 failed$/m, "no summary line:\n" + out);
		assert.match(out, /unicode: héllo, 世界 ✓/, "multi-byte output was garbled");
		assert.match(page.easyfs.readTextFile("/home/out/result.txt"), /failed=0/);
		if (order.includes("before")) console.log("      " + out.match(/^\d+ passed.*$/m)[0] + " inside Go");
	});
}

await report("page API", () => {
	const { easyfs } = newPage([easyfsSource]);
	easyfs.writeFile("a/b/c.txt", "hello");
	assert.equal(easyfs.readTextFile("/a/b/c.txt"), "hello");
	easyfs.writeFile("/a/b/c.txt", new Uint8Array([104, 105]));
	assert.equal(easyfs.readTextFile("/a/b/c.txt"), "hi");
	easyfs.writeFile("/bin.dat", new Uint8Array([0, 255]).buffer);
	assert.deepEqual([...easyfs.readFile("/bin.dat")], [0, 255]);
	assert.deepEqual([...easyfs.readdir("/")], ["a", "bin.dat", "tmp"]);
	assert.equal(easyfs.exists("/a/b"), true);
	assert.equal(easyfs.stat("/a/b").isDirectory, true);
	assert.equal(easyfs.stat("/a/b/c.txt").size, 2);
	assert.ok(easyfs.stat("/a/b/c.txt").modified instanceof Date);
	easyfs.mkdir("/x/y/z");
	assert.equal(easyfs.stat("/x/y/z").isDirectory, true);
	easyfs.remove("/a");
	assert.equal(easyfs.exists("/a/b/c.txt"), false);
	assert.deepEqual([...easyfs.readdir("/")], ["bin.dat", "tmp", "x"]);
	assert.throws(() => easyfs.readFile("/missing"), { code: "ENOENT" });
	assert.throws(() => easyfs.readFile("/x"), { code: "EISDIR" });
	assert.throws(() => easyfs.readdir("/bin.dat"), { code: "ENOTDIR" });
	assert.throws(() => easyfs.remove("/"), { code: "EBUSY" });
	assert.throws(() => easyfs.mkdir("/bin.dat/sub"), { code: "ENOTDIR" });
});

await report("output goes to the console when onOutput is not set", async () => {
	const page = newPage([easyfsSource, wasmExecSource]);
	const lines = [];
	page.console = { log: (s) => lines.push(s), error: (s) => lines.push("ERR " + s) };
	const encode = (s) => new TextEncoder().encode(s);
	page.fs.writeSync(1, encode("one\ntw"));
	page.fs.writeSync(1, encode("o\n"));
	page.fs.writeSync(2, encode("oops\n"));
	assert.deepEqual(lines, ["one", "two", "ERR oops"]);
});

console.log(failures ? `\n${failures} failed` : "\nall passed");
process.exit(failures ? 1 : 0);
