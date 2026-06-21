// Main-thread coordinator over a pool of brute-worker.js wasm workers.
//
//   const solver = await BruteSolver.init({ workers: navigator.hardwareConcurrency });
//   const { word, note } = await solver.crack({ cells, hash, decanonHint, onProgress });
//   solver.dispose();
//
// `cells` is one per character: { fixed:"k" } for a known letter, or
// { fixed:"", alphabet:["a","á",...] } for a position to search. `hash` is a
// uint32 number, `decanonHint` an array of base36 digits (one per character).
//
// crack() splits the largest free position's alphabet across the workers and
// resolves on the first decanon-confirmed ("✔") match, terminating the rest.
"use strict";

class BruteSolver {
	constructor(n) {
		this.n = n;
		this.workers = [];
	}

	static async init({ workers } = {}) {
		const n = Math.max(1, workers || navigator.hardwareConcurrency || 4);
		const s = new BruteSolver(n);
		await s._spawn();
		return s;
	}

	_spawnOne() {
		return new Promise((resolve) => {
			const w = new Worker("brute-worker.js");
			const onReady = (e) => {
				if (e.data && e.data.type === "ready") {
					w.removeEventListener("message", onReady);
					resolve(w);
				}
			};
			w.addEventListener("message", onReady);
		});
	}

	async _spawn() {
		this.workers = await Promise.all(
			Array.from({ length: this.n }, () => this._spawnOne())
		);
	}

	// terminate every worker and bring the pool back to full strength
	async _refresh() {
		for (const w of this.workers) w.terminate();
		await this._spawn();
	}

	dispose() {
		for (const w of this.workers) w.terminate();
		this.workers = [];
	}

	crack({ cells, hash, decanonHint, onProgress, onMatch }) {
		const wordLen = cells.length;
		const free = [];
		for (let i = 0; i < wordLen; i++) if (!cells[i].fixed) free.push(i);

		// build the per-worker jobs by slicing one free position's alphabet
		let jobsCells;
		if (free.length === 0) {
			jobsCells = [cells];
		} else {
			let splitPos = free[0];
			for (const p of free) {
				if (cells[p].alphabet.length > cells[splitPos].alphabet.length) splitPos = p;
			}
			const alpha = cells[splitPos].alphabet;
			const n = Math.min(this.workers.length, alpha.length);
			jobsCells = [];
			for (let j = 0; j < n; j++) {
				const lo = Math.floor((j * alpha.length) / n);
				const hi = Math.floor(((j + 1) * alpha.length) / n);
				if (hi <= lo) continue;
				const jc = cells.map((c) => ({ ...c }));
				jc[splitPos] = { fixed: "", alphabet: alpha.slice(lo, hi) };
				jobsCells.push(jc);
			}
		}

		const counters = new Array(jobsCells.length).fill(0);
		let pending = jobsCells.length;
		let settled = false;

		return new Promise((resolve) => {
			const done = async (result, refresh) => {
				if (settled) return;
				settled = true;
				for (let j = 0; j < jobsCells.length; j++) this.workers[j].onmessage = null;
				if (refresh) await this._refresh(); // stop stragglers, restore the pool
				resolve(result);
			};

			for (let j = 0; j < jobsCells.length; j++) {
				const w = this.workers[j];
				w.onmessage = (e) => {
					const m = e.data;
					if (m.type === "progress") {
						counters[j] = m.counter;
						if (onProgress) onProgress(counters.reduce((a, b) => a + b, 0), m.word);
					} else if (m.type === "found") {
						if (onMatch) onMatch(m.word, m.note);
						if (m.note === "✔") done({ word: m.word, note: "✔" }, true);
					} else if (m.type === "done") {
						pending--;
						if (pending === 0) done({ word: null, note: null }, false);
					}
				};
				w.postMessage({
					type: "job",
					job: { hash, cells: jobsCells[j], decanonHint: decanonHint || [] },
				});
			}
		});
	}
}

if (typeof module !== "undefined") module.exports = { BruteSolver };
