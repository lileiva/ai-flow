// Engineering practices adopted in 4.1: each agent keeps the section that carries the practice.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT } from '../lib/plugin-files.mjs';

const read = (f) => fs.readFileSync(path.join(PLUGIN_ROOT, f), 'utf8');

test('debugger builds a feedback loop before investigating, ranks hypotheses and tags debug logs', () => {
  const md = read('agents/debugger.md');
  assert.ok(md.indexOf('Build a feedback loop') < md.indexOf('Root Cause Investigation'), 'loop phase comes first');
  assert.match(md, /3 to 5 falsifiable hypotheses, ranked/);
  assert.match(md, /\[DEBUG-[a-z0-9]+\]/);
});

test('verifier reviews the diff on a standards axis and a spec axis, reported side by side', () => {
  const md = read('agents/verifier.md');
  assert.match(md, /## Code Review/);
  assert.match(md, /Axis 1, Standards/);
  assert.match(md, /Axis 2, Spec/);
  assert.match(md, /without merging or reranking/);
});

test('planner lists test seams and slices work (vertical, fresh-context sized, prefactor, expand and contract)', () => {
  const md = read('agents/planner.md');
  assert.match(md, /## Test Seams/);
  assert.match(md, /## Slicing/);
  assert.match(md, /Prefactor first/);
  assert.match(md, /expand and contract/);
});

test('archivist report carries a retro section', () => {
  assert.match(read('agents/archivist.md'), /## Retro/);
});

// ---- 4.2 ----

test('explorer and planner read past Retro sections from archive reports', () => {
  for (const f of ['agents/explorer.md', 'agents/planner.md']) assert.match(read(f), /archive-report Retro/, f);
});

test('apply records a baseline that implementers and the verifier read', () => {
  assert.match(read('skills/coordinating-apply/SKILL.md'), /flow\/\{change\}\/apply-baseline/);
  assert.match(read('agents/verifier.md'), /## Baseline[\s\S]*pre-existing/);
  assert.match(read('agents/implementer.md'), /\*\*Baseline:\*\*/);
});

test('implementer checks review findings before fixing and searches before writing', () => {
  const md = read('agents/implementer.md');
  assert.match(md, /### Rework: receiving review findings/);
  assert.match(md, /\*\*Search before writing:\*\*/);
});

test('verifier runs the change for real and keeps its Verdict section', () => {
  const md = read('agents/verifier.md');
  assert.match(md, /## Manual Run[\s\S]*actual output/);
  assert.match(md, /## Verdict\n/);
});

// ---- 4.4 ----

test('debugger attacks the premise after two failed fixes', () => {
  assert.match(read('agents/debugger.md'), /Attack the premise after two failed fixes/);
});

test('TDD guide has the return-nothing check for tautological tests', () => {
  assert.match(read('skills/_shared/tdd-protocol.md'), /would it pass if every function returned nothing/);
});

test('designer carries design principles', () => {
  const md = read('agents/designer.md');
  assert.match(md, /## Design Principles/);
  for (const p of ['Data shape first', 'Make illegal states unrepresentable', 'Validate at the boundary', 'Idempotent operations', 'One writer for shared state', 'Subtract before you add']) assert.ok(md.includes(p), p);
});

test('implementer commit body says why, what and how it was proven', () => {
  assert.match(read('agents/implementer.md'), /why the change was needed, what changed, and how it was proven/);
});

test('verifier quality gates are optional and never install tools', () => {
  const md = read('agents/verifier.md');
  assert.match(md, /## Quality Gates \(optional\)/);
  assert.match(md, /Installing a tool is not part of verify/);
});

// ---- 4.5 ----

test('implementer writes comments only for what code cannot say and checks them in self-review', () => {
  const md = read('agents/implementer.md');
  assert.match(md, /\*\*Comments:\*\* make the code explain itself first/);
  assert.match(md, /every comment you added/);
});

test('debugger leaves no fix-narrating comments and verifier flags comments that do the code\'s job', () => {
  assert.match(read('agents/debugger.md'), /Leave no comment narrating the fix/);
  assert.match(read('agents/verifier.md'), /comments that do the code's job/);
});
