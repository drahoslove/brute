// Drives a BruteSolver to solve a whole tajenka automatically.
//
// It treats every horizontal row AND the vertical tajenka word as "units" that
// cross at the highlighted cells. It repeatedly cracks the cheapest unsolved
// unit, then folds the solved letters back into:
//   - the same cells (so the crossing unit shrinks), and
//   - the data-pomoc shared-letter groups (so other rows shrink).
// This mutual propagation is what bootstraps rows that have no shared cells of
// their own (their only extra constraint is the tajenka letter). Vowel cells
// search vowels only, with a full-alphabet fallback.
//
//   const auto = new AutoSolver(model, solver);
//   auto.on('unitSolved', ({id, word}) => ...);
//   await auto.run();
//
// `model` is the object returned by tajenka.html's parse().
"use strict";

const AS_CHARS = [..."oenatvsilkrdpímuázjyěcbéhřýžčšůfgúňxťóďwqχ"];
const AS_VOWELS = [..."aáeéěiíoóuúůyý"];

class AutoSolver {
	constructor(model, solver) {
		this.model = model;
		this.solver = solver;
		this.cellKnown = {}; // "row-col" -> letter (lowercase)
		this.groupLetter = {}; // data-pomoc -> letter
		this.solved = {}; // unit id -> word
		this.failed = {}; // unit id -> true
		this.handlers = {};
		this.stepDelay = 0; // ms to pause between units (purely cosmetic pacing)

		// hashe[0] is the tajenka word; hashe[i+1] lines up with rowNums[i]
		const offset = model.hashe.length === model.rowNums.length + 1 ? 1 : 0;

		// build the units (rows + the vertical tajenka word)
		this.units = [];
		model.rowNums.forEach((row, i) => {
			this.units.push(this._makeUnit("row " + row, model.rowsMap[row], model.hashe[i + offset]));
		});
		if (offset === 1) {
			const highlights = model.rowNums
				.map((row) => model.rowsMap[row].find((c) => c.highlight))
				.filter(Boolean);
			if (highlights.length) {
				this.tajenkaUnit = this._makeUnit("tajenka", highlights, model.hashe[0]);
				this.units.push(this.tajenkaUnit);
			}
		}

		// seed any letters the page already contains (partially solved dumps)
		for (const r of model.rowNums) {
			for (const c of model.rowsMap[r]) if (c.value) this._learn(c, c.value.toLowerCase());
		}
	}

	_makeUnit(id, cells, hasheLine) {
		const items = String(hasheLine || "").split(",");
		const hintStr = items[items.length - 1] || "";
		return {
			id,
			cells,
			hash: parseInt(items[0], 36) >>> 0,
			hint: [...hintStr].map((c) => parseInt(c, 36)),
		};
	}

	on(event, cb) {
		(this.handlers[event] = this.handlers[event] || []).push(cb);
		return this;
	}
	_emit(event, data) {
		(this.handlers[event] || []).forEach((cb) => cb(data));
	}

	_learn(cell, letter) {
		this.cellKnown[`${cell.row}-${cell.col}`] = letter;
		if (cell.pomoc && !this.groupLetter[cell.pomoc]) {
			this.groupLetter[cell.pomoc] = letter;
			const g = this.model.groups[cell.pomoc];
			if (g) for (const gc of g.cells) this.cellKnown[`${gc.row}-${gc.col}`] = letter;
		}
	}

	_letterOf(cell) {
		return (
			this.cellKnown[`${cell.row}-${cell.col}`] ||
			(cell.value && cell.value.toLowerCase()) ||
			(cell.pomoc && this.groupLetter[cell.pomoc]) ||
			null
		);
	}

	_buildCells(cells, relaxVowels = false) {
		return cells.map((c) => {
			const letter = this._letterOf(c);
			if (letter) return { fixed: letter };
			return { fixed: "", alphabet: c.vowel && !relaxVowels ? AS_VOWELS : AS_CHARS };
		});
	}

	_sizeOf(builtCells) {
		return builtCells.reduce((s, c) => s * (c.fixed ? 1 : c.alphabet.length), 1);
	}

	_apply(unit, word) {
		const runes = [...word];
		unit.cells.forEach((c, i) => {
			if (runes[i]) this._learn(c, runes[i]);
		});
		this.solved[unit.id] = word;
	}

	tajenka() {
		return this.model.rowNums
			.map((r) => {
				const h = this.model.rowsMap[r].find((c) => c.highlight);
				return h ? this.cellKnown[`${h.row}-${h.col}`] || "·" : "";
			})
			.join("");
	}

	async _crackUnit(unit) {
		const wire = {
			hash: unit.hash,
			decanonHint: unit.hint,
			onProgress: (counter, word) => this._emit("progress", { id: unit.id, counter, word }),
			onMatch: (word, note) => this._emit("match", { id: unit.id, word, note }),
		};
		let res = await this.solver.crack({ cells: this._buildCells(unit.cells, false), ...wire });
		if (!res.word) {
			// vowel restriction may have been too strict — retry with full alphabets
			res = await this.solver.crack({ cells: this._buildCells(unit.cells, true), ...wire });
		}
		return res.word || null;
	}

	async run() {
		for (;;) {
			let best = null;
			for (const unit of this.units) {
				if (this.solved[unit.id] || this.failed[unit.id]) continue;
				const size = this._sizeOf(this._buildCells(unit.cells));
				if (!best || size < best.size) best = { unit, size };
			}
			if (!best) break;

			this._emit("unitStart", { id: best.unit.id, size: best.size });
			const word = await this._crackUnit(best.unit);
			if (word) {
				this._apply(best.unit, word);
				this._emit("unitSolved", { id: best.unit.id, word });
				this._emit("tajenka", { value: this.tajenka() });
			} else {
				this.failed[best.unit.id] = true;
				this._emit("unitFailed", { id: best.unit.id });
			}
			// brief breather so each result registers before the next row starts
			if (this.stepDelay) await new Promise((r) => setTimeout(r, this.stepDelay));
		}
		this._emit("done", { tajenka: this.tajenka(), solved: this.solved, failed: this.failed });
	}
}

if (typeof module !== "undefined") module.exports = { AutoSolver, AS_CHARS, AS_VOWELS };
