// Web Worker that hosts one wasm instance of the cracker.
// Protocol:
//   main → worker: { type:'job', job:{ hash, cells, decanonHint } }
//   worker → main: { type:'ready' }
//                  { type:'progress', counter, word }
//                  { type:'found', word, note }   // note: "✔" | "?" | "×"
//                  { type:'done', found, word }
// The wasm search runs synchronously and blocks this worker, so cancellation is
// done by the main thread via worker.terminate() (then respawn).
"use strict";

importScripts("wasm_exec.js");

const go = new Go();

async function init() {
	let instance;
	try {
		const result = await WebAssembly.instantiateStreaming(fetch("brute.wasm"), go.importObject);
		instance = result.instance;
	} catch (e) {
		// fallback if the server didn't send application/wasm
		const bytes = await (await fetch("brute.wasm")).arrayBuffer();
		instance = (await WebAssembly.instantiate(bytes, go.importObject)).instance;
	}
	go.run(instance); // suspends at select{}, leaving globalThis.bruteSearch registered
	postMessage({ type: "ready" });
}
init();

let lastPost = 0;

onmessage = (e) => {
	const msg = e.data;
	if (msg.type !== "job") return;

	let lastWord = "";
	const onProgress = (counter, word) => {
		lastWord = word;
		const now = Date.now();
		if (now - lastPost >= 100) { // throttle cross-thread chatter
			lastPost = now;
			postMessage({ type: "progress", counter, word });
		}
	};
	const onFound = (word, note) => {
		postMessage({ type: "found", word, note });
	};

	const res = bruteSearch(JSON.stringify(msg.job), onProgress, onFound);
	postMessage({ type: "done", found: !!(res && res.found), word: lastWord });
};
