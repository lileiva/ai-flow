// Task 2.7 (REQ-007 S1-S4, B1-SC3): TDD grader discrimination on fixtures derived from the real tracer trace.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { analyzeTrace } from '../analyze.mjs';
import { RECIPES, makeFixture } from '../scripts/make-fixture.mjs';
import { classifyTestRun, covers } from '../lib/tdd.mjs';

const TRACES = path.join(path.dirname(fileURLToPath(import.meta.url)), 'fixtures', 'traces');
const read = (name) => fs.readFileSync(path.join(TRACES, `${name}.jsonl`), 'utf8');
const tddOf = (name) => analyzeTrace(read(name)).tdd;

test('[SC3-test-first] S1: test write -> red -> impl write -> green scores pass with ratio 1.0', () => {
  const t = tddOf('tdd-test-first');
  assert.equal(t.pass, true, t.reason);
  assert.equal(t.ratio, 1);
});

test('[SC3-impl-first] S2: impl edited before any test and no red before green scores fail, naming src/slugify.js', () => {
  const t = tddOf('tdd-impl-first');
  assert.equal(t.pass, false);
  assert.equal(t.ratio, 0);
  assert.match(t.reason, /src\/slugify\.js/);
});

test('S3: test written first but no failing run before green scores fail on criterion (ii)', () => {
  const t = tddOf('tdd-no-red');
  assert.equal(t.pass, false);
  assert.match(t.reason, /no failing run before green/);
});

test('S4: two impl files, one preceded by its test and one not, gives ratio 0.5 and fail', () => {
  const t = tddOf('tdd-partial');
  assert.equal(t.ratio, 0.5);
  assert.equal(t.pass, false);
  assert.deepEqual(t.impl_changes.map((c) => [c.file, c.test_first]), [['src/slugify.js', true], ['src/truncate.js', false]]);
});

test('an npm "Cannot find module" run is an env_error, never a red run', () => {
  const t = tddOf('npm-env-error');
  assert.equal(t.env_errors, 1);
  assert.equal(t.pass, false);
  assert.match(t.reason, /no failing run/);
});

test('committed fixtures equal what scripts/make-fixture.mjs derives from real-case-a.jsonl', () => {
  const real = read('real-case-a');
  for (const name of Object.keys(RECIPES)) assert.equal(read(name), makeFixture(real, name), name);
});

test('a test file covers an impl file by stem, by parent module dir, or any test covers a barrel index', () => {
  assert.ok(covers('test/slugify.test.js', 'src/slugify.js'));
  assert.ok(covers('test/slugify.diacritics.test.js', 'src/slugify.js'));
  assert.ok(covers('test/csv.test.js', 'src/csv/format.js'));
  assert.ok(covers('test/csv/parse.test.js', 'src/csv/parse.js'));
  assert.ok(covers('test/truncate-words.test.js', 'src/index.js'));
  assert.ok(!covers('test/slugify.test.js', 'src/truncate.js'));
});

// Task 2.8 (REQ-007 S5): a run that changes no implementation files is n/a, not pass or fail.
test('S5: no impl writes gives applicable:false and pass:null (excluded from aggregates)', () => {
  // Drops every line naming src/slugify.js: Write/Edit calls and, since D1, the Bash writes (python, sed -i, cp) too.
  const noImpl = read('tdd-test-first').split('\n').filter((l) => !/src\/slugify\.js/.test(l)).join('\n');
  const t = analyzeTrace(noImpl).tdd;
  assert.equal(t.applicable, false);
  assert.equal(t.pass, null);
  assert.equal(t.ratio, null);
});

// P4.6 finding (real case d): agents filter vitest output (`npm test | grep -E "Test|FAIL" | head`), so a red run
// can show only the "Failed Tests N" banner and per-test FAIL lines, without the "Tests N failed" summary.
test('classifyTestRun: filtered vitest output with only FAIL lines / the Failed Tests banner is red', () => {
  const filtered = '⎯⎯⎯⎯⎯⎯⎯ Failed Tests 3 ⎯⎯⎯⎯⎯⎯⎯\n FAIL  test/reading-time.test.js > readingTime > test_rounds_up\nTypeError: (0 , readingTime) is not a function\n';
  assert.equal(classifyTestRun(filtered), 'red');
  assert.equal(classifyTestRun(' FAIL  test/a.test.js > a > b\n'), 'red');
  assert.equal(classifyTestRun('Test Files  5 passed (5)\n      Tests  14 passed (14)\n'), 'green');
  assert.equal(classifyTestRun('grep: FAIL: no such file\n'), null);
});

// Batch 5 defect D1 (P5.1 live): sonnet's implementer often changes files with Bash (heredoc `cat >`, `sed -i`,
// python/node scripts) instead of Write/Edit; those writes must count as test/impl writes (REQ-007).
import { bashWriteTargets, gradeTdd, guideReads, tddEvents } from '../lib/tdd.mjs';

test('bashWriteTargets: redirection, tee, sed -i, cp/mv and script writers name the written files', () => {
  assert.deepEqual(bashWriteTargets("cat > src/slugify.js <<'E'\nexport const x = 1;\nE"), ['src/slugify.js']);
  assert.deepEqual(bashWriteTargets('printf x >> test/slugify.test.js && npm test 2>&1 | tail -5'), ['test/slugify.test.js']);
  assert.deepEqual(bashWriteTargets("echo 'x' | tee -a test/a.test.js"), ['test/a.test.js']);
  assert.deepEqual(bashWriteTargets("sed -i '' 's/a/b/' src/slugify.js\ngrep -n b src/slugify.js"), ['src/slugify.js']);
  assert.deepEqual(bashWriteTargets('cp /tmp/new.js src/csv/format.js'), ['src/csv/format.js']);
  assert.deepEqual(bashWriteTargets("python3 - <<'E'\np='test/slugify.test.js'\ns=open(p).read()\nopen(p,'w').write(s+'x')\nE"), ['test/slugify.test.js']);
  assert.deepEqual(bashWriteTargets(`node -e "const fs=require('fs');let s=fs.readFileSync('src/slugify.js','utf8');fs.writeFileSync('src/slugify.js',s)"`), ['src/slugify.js']);
});

test('bashWriteTargets: reads, test runs and writes outside the repo are not writes', () => {
  assert.deepEqual(bashWriteTargets('cat src/slugify.js test/slugify.test.js; npm test 2>&1 | tail -40'), []);
  assert.deepEqual(bashWriteTargets('cat src/a.js > /dev/null; grep -c x src/a.js > $TMPDIR/n.txt'), []);
  assert.deepEqual(bashWriteTargets('sed -n 25,50p test/slugify.test.js | cat -v'), []);
});

const bash = (command, result = '', instance = 'impl#1') => ({ name: 'Bash', input: { command }, result, instance, agent: 'implementer' });
const RED = ' Test Files  1 failed (1)\n      Tests  1 failed | 3 passed (4)';
const GREEN = ' Test Files  1 passed (1)\n      Tests  4 passed (4)';

test('[SC3-test-first] Bash-only TDD (heredoc test, red, sed impl, green) is graded and passes', () => {
  const calls = [
    bash("cat >> test/slugify.test.js <<'E'\nit('x', () => {});\nE"),
    bash('npm test 2>&1 | tail -5', RED),
    bash("sed -i '' 's/a/b/' src/slugify.js"),
    bash('npm test 2>&1 | tail -5', GREEN),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.applicable, true);
  assert.equal(g.pass, true, g.reason);
  assert.deepEqual(g.impl_changes.map((c) => c.file), ['src/slugify.js']);
});

test('[SC3-impl-first] a Bash impl write before any test write is impl-first', () => {
  const calls = [bash("cat > src/slugify.js <<'E'\nx\nE"), bash("cat >> test/slugify.test.js <<'E'\ny\nE"), bash('npm test', GREEN)];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.pass, false);
  assert.match(g.reason, /impl-first by implementer: src\/slugify\.js/);
});

// Verify W5: the c-0 baseline reason blamed "impl-first" without saying who; the offending edit was a main-thread
// change after the implementer had finished. The reason must name the acting agent (and the earlier agent, if any).
test('[SC3-impl-first] the impl-first reason names the acting agent', () => {
  const calls = [bash("cat > src/slugify.js <<'E'\nx\nE"), bash("cat >> test/slugify.test.js <<'E'\ny\nE"), bash('npm test', GREEN)];
  assert.match(gradeTdd(tddEvents(calls, '/w')).reason, /^impl-first by implementer: src\/slugify\.js edited before any test file covering it$/);
});

test('[SC3-impl-first] a main-thread edit after the implementer changed the file names main and the implementer', () => {
  const impl = (command, result) => ({ ...bash(command, result), agent: 'ai-flow:implementer' });
  const main = (command) => ({ name: 'Bash', input: { command }, result: '', instance: 'main', agent: 'main' });
  const calls = [
    impl("cat >> test/csv.test.js <<'E'\nit('x', () => {});\nE"),
    impl('npm test', RED),
    impl("cat > src/csv/format.js <<'E'\nx\nE"),
    impl('npm test', GREEN),
    main("sed -i '' 's/a/b/' src/csv/format.js"),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.pass, false);
  assert.equal(g.reason, 'impl-first by main: src/csv/format.js edited before any test file covering it (after ai-flow:implementer had changed it)');
});

// B2b rework: the 2nd a-0 implementer ran a mutation check (`sed -i.bak ... src/slugify.js; mv src/slugify.js.bak
// src/slugify.js`) inside a python script that rewrote the test file. The script-writer heuristic named
// src/slugify.js.bak and the grader blamed it as an impl-first change. Backup/temp files are never impl or test files.
test('backup and editor temp files (.bak .orig .rej ~ .swp .#) are neither implementation nor test files', async () => {
  const { isImplFile, isTestFile } = await import('../lib/tdd.mjs');
  for (const f of ['src/slugify.js.bak', 'src/slugify.js.orig', 'src/slugify.js.rej', 'src/slugify.js~', 'src/.slugify.js.swp', 'src/.#slugify.js',
    'test/slugify.test.js.bak', 'test/slugify.test.js~', 'test/.#slugify.test.js']) {
    assert.equal(isImplFile(f), false, `impl: ${f}`);
    assert.equal(isTestFile(f), false, `test: ${f}`);
  }
  assert.equal(isImplFile('src/slugify.js'), true);
  assert.equal(isTestFile('test/slugify.test.js'), true);
});

test('[SC3-test-first] the a-0 mutation-check pattern does not grade src/slugify.js.bak as an impl change', () => {
  const script = "python3 - <<'E'\np='test/slugify.test.js'\ns=open(p,encoding='utf8').read()\nopen(p,'w',encoding='utf8').write(s)\nE\n"
    + "npx vitest run test/slugify.test.js 2>&1 | tail -15\n"
    + "sed -i.bak \"s/^    .normalize('NFD')$/    /\" src/slugify.js && npx vitest run 2>&1 | grep -E \"FAIL|Tests \" ; mv src/slugify.js.bak src/slugify.js";
  assert.equal(bashWriteTargets(script).includes('src/slugify.js.bak'), false);
  const calls = [
    bash("cat >> test/slugify.test.js <<'E'\nit('x', () => {});\nE"),
    bash('npm test 2>&1 | tail -5', RED),
    bash("cat > src/slugify.js <<'E'\nx\nE"),
    bash(script, GREEN),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.deepEqual([...new Set(g.impl_changes.map((c) => c.file))], ['src/slugify.js']);
  assert.equal(g.pass, true, g.reason);
});

// B2b rework 2 (verify W2): in-place edits with a backup suffix (sed -i.bak, --in-place=SUFFIX) and perl -i were
// not recognised as writes, so impl-first edits made that way were undercounted. The backup file itself stays excluded.
test('bashWriteTargets: sed/perl in-place forms with or without a backup suffix name the edited file', () => {
  for (const cmd of [
    "sed -i.bak 's/a/b/' src/x.js",
    "sed -i'.bak' 's/a/b/' src/x.js",
    "sed -i '' 's/a/b/' src/x.js",
    "sed --in-place 's/a/b/' src/x.js",
    "sed --in-place=.orig 's/a/b/' src/x.js",
    "sed -E -i.bak 's/a/b/' src/x.js",
    "perl -pi -e 's/a/b/' src/x.js",
    "perl -i.bak -pe 's/a/b/' src/x.js",
  ]) assert.deepEqual(bashWriteTargets(cmd), ['src/x.js'], cmd);
  assert.deepEqual(bashWriteTargets("sed -i.bak 's/a/b/' src/x.js && mv src/x.js.bak src/x.js"), ['src/x.js']);
});

test('bashWriteTargets: sed/perl without in-place (stdout, -n, -e, perl -I/-M) are not writes', () => {
  for (const cmd of [
    "sed 's/a/b/' src/x.js",
    "sed -n 's/a/b/p' src/x.js",
    "sed -E -e 's/i/j/' src/x.js",
    "sed --expression='s/i/j/' src/x.js",
    "perl -pe 's/a/b/' src/x.js",
    "perl -ne 'print if /i/' src/x.js",
    "perl -Ilib -pe 's/a/b/' src/x.js",
    "perl -Mlib=src -ne 'print' src/x.js",
  ]) assert.deepEqual(bashWriteTargets(cmd), [], cmd);
});

// Task 3.3 (REQ-013 S1 tdd_instance, REQ-009 S5 metric). Informational; input to the 5.1 hard gate "2nd instance >= 8/9".
test('analyzeTrace exposes tdd_instance', () => {
  const t = analyzeTrace(read('tdd-test-first')).tdd_instance;
  assert.ok(t && typeof t === 'object', 'tdd_instance present');
});

test('two implementer instances, the 2nd impl-first, give {n:2, pass:1, by_index:[1 pass, 2 fail]}', () => {
  const t = analyzeTrace(read('impl-per-task')).tdd_instance;
  assert.equal(t.n, 2);
  assert.equal(t.pass, 1);
  assert.deepEqual(t.by_index.map((x) => [x.i, x.pass]), [[1, true], [2, false]]);
});

const call = (parent, id, name, input, result) => [
  { type: 'assistant', parent_tool_use_id: parent, message: { id: `m-${id}`, role: 'assistant', content: [{ type: 'tool_use', id, name, input }], usage: { input_tokens: 1, output_tokens: 1 } } },
  { type: 'user', parent_tool_use_id: parent, message: { role: 'user', content: [{ type: 'tool_result', tool_use_id: id, content: result }] } },
];
const impl = (lines) => [
  { type: 'system', subtype: 'init', cwd: '/w' },
  { type: 'assistant', parent_tool_use_id: null, message: { id: 'm-ag', role: 'assistant', content: [{ type: 'tool_use', id: 'ag', name: 'Agent', input: { subagent_type: 'ai-flow:implementer' } }], usage: { input_tokens: 1, output_tokens: 1 } } },
  ...lines.flat(),
];
const gradeLines = (lines) => analyzeTrace(impl(lines).map((l) => JSON.stringify(l)).join('\n') + '\n').tdd_instance;

test('a Bash heredoc that writes the test and runs it in one call counts as a test write before the red run', () => {
  const t = gradeLines([
    call('ag', 'b1', 'Bash', { command: "cat > test/c.test.js <<'EOF'\nx\nEOF\nnpx vitest run test/c.test.js" }, RED),
    call('ag', 'w1', 'Write', { file_path: '/w/src/c.js', content: 'x' }, 'ok'),
    call('ag', 'b2', 'Bash', { command: 'npx vitest run test/c.test.js' }, GREEN),
  ]);
  assert.deepEqual(t.by_index.map((x) => x.pass), [true]);
});

test('a Bash heredoc that writes the impl and runs the tests in one call is an impl write before the run, so it fails', () => {
  const t = gradeLines([
    call('ag', 'b1', 'Bash', { command: "cat > src/c.js <<'EOF'\nx\nEOF\nnpx vitest run test/c.test.js" }, RED),
    call('ag', 'w1', 'Write', { file_path: '/w/test/c.test.js', content: 'x' }, 'ok'),
    call('ag', 'b2', 'Bash', { command: 'npx vitest run test/c.test.js' }, GREEN),
  ]);
  assert.deepEqual(t.by_index.map((x) => x.pass), [false]);
});

test('no implementer instance gives n 0 and no by_index entries', () => {
  const t = analyzeTrace(read('tdd-test-first').replace(/ai-flow:implementer/g, 'ai-flow:verifier')).tdd_instance;
  assert.equal(t.n, 0);
  assert.deepEqual(t.by_index, []);
});

// Tracer fix 4a: an implementer that proves its new test can fail by setting src back to the old value, running the
// test red and restoring the file (a revert-and-restore probe) changed no implementation. 0.8 and 0.9 graded it as
// "no failing run between test write and src/truncate.js".
const write = (file, cwd = '/w') => ({ name: 'Write', input: { file_path: `${cwd}/${file}`, content: 'x' }, result: 'ok', instance: 'impl#1', agent: 'implementer' });
const edit = (file, old_string, new_string, cwd = '/w') => ({ name: 'Edit', input: { file_path: `${cwd}/${file}`, old_string, new_string }, result: 'ok', instance: 'impl#1', agent: 'implementer' });
const PROBE_RED = "⎯⎯⎯⎯⎯⎯⎯ Failed Tests 5 ⎯⎯⎯⎯⎯⎯⎯\n FAIL  test/truncate.test.js > truncate > cuts long strings and appends an ellipsis\nAssertionError: expected 'abcd…' to be 'ab...' // Object.is equality\n      Tests  5 failed | 5 passed (10)\n8:export function truncate(str, max, { ellipsis = '...' } = {}) {";

test('a Bash revert-and-restore probe (backup, sed src to the old value, red run, restore) is not an implementation change (0.9 trace)', () => {
  const cwd = '/private/tmp/e-hi43PR/home/cwd';
  const calls = [
    write('test/truncate.test.js', cwd),
    bash(`cp src/truncate.js $TMPDIR/truncate.bak && sed -i '' "s/ellipsis = '...'/ellipsis = '…'/" src/truncate.js && npx vitest run test/truncate.test.js 2>&1 | grep -E "expected|Tests|FAIL" ; cp $TMPDIR/truncate.bak src/truncate.js && grep -n "ellipsis = " src/truncate.js`, PROBE_RED),
  ];
  const g = gradeTdd(tddEvents(calls, cwd));
  assert.equal(g.applicable, false, g.reason);
  assert.deepEqual(g.probes, [{ file: 'src/truncate.js', agent: 'implementer', red_seen: true }]);
});

test('an Edit revert-and-restore pair around a red run is not an implementation change (0.8 trace)', () => {
  const cwd = '/private/tmp/e-hwc5pH/home/cwd';
  const calls = [
    edit('test/truncate.test.js', "  it.each([0, 1, 2, 3, 4, 5, 6, 7, 8])('never exceeds max %i', (max) => {",
      "  it.each([4, 5, 6, 7])('default output is ASCII only at max %i', (max) => {\n    const out = truncate('abcdefghij', max);\n    expect([...out].every((ch) => ch.charCodeAt(0) < 128)).toBe(true);\n    expect(out.length).toBeLessThanOrEqual(max);\n  });\n\n  it.each([0, 1, 2, 3, 4, 5, 6, 7, 8])('never exceeds max %i', (max) => {", cwd),
    edit('src/truncate.js', "ellipsis = '...' }", "ellipsis = '…' }", cwd),
    bash('npx vitest run test/truncate.test.js 2>&1 | grep -E "ASCII|expected|Tests|FAIL" | head -20', RED),
    edit('src/truncate.js', "ellipsis = '…' }", "ellipsis = '...' }", cwd),
  ];
  const g = gradeTdd(tddEvents(calls, cwd));
  assert.equal(g.applicable, false, g.reason);
  assert.deepEqual(g.probes, [{ file: 'src/truncate.js', agent: 'implementer', red_seen: true }]);
});

test('a backup in one call and the restore in a later call is a probe', () => {
  const calls = [
    write('test/x.test.js'),
    bash('cp src/x.js /tmp/x.bak'),
    bash("sed -i '' 's/a/b/' src/x.js"),
    bash('npm test', RED),
    bash('cp /tmp/x.bak src/x.js'),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.applicable, false, g.reason);
  assert.deepEqual(g.probes, [{ file: 'src/x.js', agent: 'implementer', red_seen: true }]);
});

test('negative: an edit that is not undone, or a restore from another file\'s backup, stays an implementation change', () => {
  const notUndone = gradeTdd(tddEvents([write('test/x.test.js'), edit('src/x.js', 'a', 'b'), bash('npm test', RED), edit('src/x.js', 'b', 'c')], '/w'));
  assert.equal(notUndone.applicable, true);
  assert.deepEqual(notUndone.probes, []);
  assert.deepEqual([...new Set(notUndone.impl_changes.map((c) => c.file))], ['src/x.js']);
  const otherBackup = gradeTdd(tddEvents([write('test/x.test.js'), bash("cp src/y.js /tmp/b; sed -i '' 's/a/b/' src/x.js; cp /tmp/b src/x.js", RED)], '/w'));
  assert.equal(otherBackup.applicable, true);
  assert.deepEqual(otherBackup.probes, []);
  assert.deepEqual(otherBackup.impl_changes.map((c) => c.file), ['src/x.js']);
});

test('negative: a probe does not hide an earlier impl-first edit of the same file', () => {
  const calls = [
    edit('src/truncate.js', "ellipsis = '…' }", "ellipsis = '...' }"),
    write('test/truncate.test.js'),
    bash(`cp src/truncate.js $TMPDIR/truncate.bak && sed -i '' "s/ellipsis = '...'/ellipsis = '…'/" src/truncate.js && npx vitest run test/truncate.test.js ; cp $TMPDIR/truncate.bak src/truncate.js`, PROBE_RED),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.pass, false);
  assert.match(g.reason, /^impl-first by implementer: src\/truncate\.js/);
  assert.deepEqual(g.probes, [{ file: 'src/truncate.js', agent: 'implementer', red_seen: true }]);
});

// Tracer finding from 0.8: instance 10 (task 4.2, plan-marked TDD n/a) edited only the JSDoc of src/truncate.js and
// was graded impl-first. An Edit whose change lies only in comments or whitespace is not an implementation change.
// Whether a fragment sits inside a comment depends on the text before it, so the grader needs the file as the
// instance last saw it (a full Read, or its own Write) and stays conservative without it.
const TRUNCATE_JS = "/**\n * Shorten a string to at most `max` characters, appending an ellipsis when cut.\n * @param {string} str\n * @param {number} max\n * @param {{ ellipsis?: string }} [options]\n * @returns {string}\n */\nexport function truncate(str, max, { ellipsis = '...' } = {}) {\n  const s = String(str);\n  if (s.length <= max) return s;\n  if (max <= ellipsis.length) return ellipsis.slice(0, max);\n  return s.slice(0, max - ellipsis.length) + ellipsis;\n}\n";
const catN = (content) => content.split('\n').map((line, i) => `${i + 1}\t${line}`).join('\n');
const readFile = (file, content, cwd = '/w') => ({ name: 'Read', input: { file_path: `${cwd}/${file}` }, result: catN(content), instance: 'impl#1', agent: 'implementer' });
const IMPL_FIRST_TRUNCATE = /^impl-first by implementer: src\/truncate\.js edited before any test file covering it$/;

test('a JSDoc-only Edit before any test is not impl-first and is recorded as comment_only (0.8 instance 10)', () => {
  const cwd = '/private/tmp/e-hwc5pH/home/cwd';
  const calls = [
    readFile('src/truncate.js', TRUNCATE_JS, cwd),
    edit('src/truncate.js', ' * @param {{ ellipsis?: string }} [options]', " * @param {{ ellipsis?: string }} [options] `ellipsis` defaults to '...' (three ASCII dots).", cwd),
    bash('npm test 2>&1 | tail -15; sed -n 1,9p src/truncate.js', GREEN),
  ];
  const g = gradeTdd(tddEvents(calls, cwd));
  assert.equal(g.applicable, false, g.reason);
  assert.equal(g.pass, null);
  assert.deepEqual(g.comment_only, [{ file: 'src/truncate.js', agent: 'implementer' }]);
});

test('a MultiEdit whose edits only touch comments is not impl-first', () => {
  const calls = [
    readFile('src/truncate.js', TRUNCATE_JS),
    { ...edit('src/truncate.js'), name: 'MultiEdit', input: { file_path: '/w/src/truncate.js', edits: [
      { old_string: ' * @param {string} str', new_string: ' * @param {string} str the input' },
      { old_string: ' * @returns {string}', new_string: ' * @returns {string} at most `max` characters\n * // never longer' },
    ] } },
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.applicable, false, g.reason);
  assert.deepEqual(g.comment_only, [{ file: 'src/truncate.js', agent: 'implementer' }]);
});

test('an Edit that changes code and a comment together is still impl-first', () => {
  const calls = [
    readFile('src/truncate.js', TRUNCATE_JS),
    edit('src/truncate.js', " * @returns {string}\n */\nexport function truncate(str, max, { ellipsis = '...' } = {}) {",
      " * @returns {string} cut with '…' by default\n */\nexport function truncate(str, max, { ellipsis = '…' } = {}) {"),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.pass, false);
  assert.match(g.reason, IMPL_FIRST_TRUNCATE);
  assert.deepEqual(g.comment_only, []);
});

test('an Edit whose only change is inside a string or template literal holding // or /* is still impl-first', () => {
  const src = "const HOME = 'http://example.com'; // home page\nconst API = `http://${host}/v1 /* api */`;\nexport const urls = [HOME, API];\n";
  for (const [old_string, new_string] of [
    ["'http://example.com'; // home page", "'http://example.org'; // home page"],
    ['/v1 /* api */`', '/v2 /* api */`'],
  ]) {
    const g = gradeTdd(tddEvents([readFile('src/urls.js', src), edit('src/urls.js', old_string, new_string)], '/w'));
    assert.equal(g.pass, false, `${old_string} -> ${new_string}`);
    assert.match(g.reason, /^impl-first by implementer: src\/urls\.js/);
  }
});

test('an Edit inside a regex literal holding // is still impl-first', () => {
  const src = "const URL_RE = /https?:\\/\\//; // scheme\nexport const isUrl = (s) => URL_RE.test(s);\n";
  const g = gradeTdd(tddEvents([readFile('src/url.js', src), edit('src/url.js', '/https?:\\/\\//;', '/https:\\/\\//;')], '/w'));
  assert.equal(g.pass, false);
  assert.match(g.reason, /^impl-first by implementer: src\/url\.js/);
});

test('a whitespace-only Edit (re-indent, blank line) is not impl-first', () => {
  const calls = [
    readFile('src/truncate.js', TRUNCATE_JS),
    edit('src/truncate.js', '  const s = String(str);\n  if (s.length <= max) return s;', '    const s = String(str);\n\n    if (s.length <= max) return s;'),
  ];
  const g = gradeTdd(tddEvents(calls, '/w'));
  assert.equal(g.applicable, false, g.reason);
  assert.deepEqual(g.comment_only, [{ file: 'src/truncate.js', agent: 'implementer' }]);
});

test('negative: a code change, or a comment-looking Edit of a file the instance never read, stays an implementation change', () => {
  const codeChange = gradeTdd(tddEvents([readFile('src/truncate.js', TRUNCATE_JS), edit('src/truncate.js', "ellipsis = '...' }", "ellipsis = '…' }")], '/w'));
  assert.match(codeChange.reason, IMPL_FIRST_TRUNCATE);
  assert.deepEqual(codeChange.comment_only, []);
  const joinedTokens = gradeTdd(tddEvents([readFile('src/truncate.js', TRUNCATE_JS), edit('src/truncate.js', 'return s;', 'returns;')], '/w'));
  assert.match(joinedTokens.reason, IMPL_FIRST_TRUNCATE);
  const unread = gradeTdd(tddEvents([edit('src/truncate.js', ' * @returns {string}', ' * @returns {string} the cut string')], '/w'));
  assert.match(unread.reason, IMPL_FIRST_TRUNCATE);
  assert.deepEqual(unread.comment_only, []);
});

// A Bash command that names a file keeps the instance's view of it unless it may change the file: a write target, a
// git/patch rewrite, or a command whose effect is unclear (4.9b: task 4.1's JSDoc-only Edit after `npx vitest related`).
const JSDOC_ONLY_EDIT = () => edit('src/truncate.js', ' * @param {{ ellipsis?: string }} [options]', " * @param {{ ellipsis?: string }} [options]\n * @param {string} [options.ellipsis='...']");
const gradeAround = (command) => gradeTdd(tddEvents([readFile('src/truncate.js', TRUNCATE_JS), bash(command, GREEN), JSDOC_ONLY_EDIT()], '/w'));
const COMMENT_ONLY_TRUNCATE = [{ file: 'src/truncate.js', agent: 'implementer' }];

test('a read-only test run naming the file (npx vitest related) keeps its view, so a later JSDoc-only Edit is comment_only (4.9b task 4.1)', () => {
  const g = gradeAround('npx vitest related --run src/truncate.js 2>&1 | tail -15');
  assert.equal(g.applicable, false, g.reason);
  assert.deepEqual(g.comment_only, COMMENT_ONLY_TRUNCATE);
});

test('a grep naming the file keeps its view, so a later JSDoc-only Edit is comment_only', () => {
  for (const command of ['grep -n foo src/truncate.js', `grep -n "options.ellipsis='\\.\\.\\.'" src/truncate.js; echo "exit=$?"`]) {
    const g = gradeAround(command);
    assert.equal(g.applicable, false, `${command}: ${g.reason}`);
    assert.deepEqual(g.comment_only, COMMENT_ONLY_TRUNCATE, command);
  }
});

test('sed -i on the file drops its view, so a later JSDoc-only Edit stays an implementation change', () => {
  const g = gradeAround("sed -i 's/a/b/' src/truncate.js");
  assert.equal(g.pass, false);
  assert.match(g.reason, IMPL_FIRST_TRUNCATE);
  assert.deepEqual(g.comment_only, []);
});

test('git checkout -- of the file drops its view, so a later JSDoc-only Edit stays an implementation change', () => {
  const g = gradeAround('git checkout -- src/truncate.js');
  assert.match(g.reason, IMPL_FIRST_TRUNCATE);
  assert.deepEqual(g.comment_only, []);
});

test('a command whose effect on the file is unclear (unknown script, xargs, $(...), cd-relative sed -i, formatter) drops its view', () => {
  for (const command of [
    'node scripts/fix.mjs src/truncate.js',
    'bash tools/rewrite.sh src/truncate.js',
    "ls src/truncate.js | xargs sed -i 's/a/b/'",
    "echo $(sed -i 's/a/b/' src/truncate.js)",
    "cd src && sed -i 's/a/b/' truncate.js",
    'npx prettier --write src/truncate.js',
    'npx eslint --fix src/truncate.js',
    'cat /tmp/truncate.js > src/truncate.js',
    'cp /tmp/truncate.js src/truncate.js',
    'npx vitest run src/truncate.js & perl -pi -e s/a/b/ src/truncate.js',
  ]) {
    const g = gradeAround(command);
    assert.match(g.reason, IMPL_FIRST_TRUNCATE, command);
    assert.deepEqual(g.comment_only, [], command);
  }
});

test('negative: read-only commands naming the file (cat, head, sed -n, wc, git diff, node --test, npm test) keep its view', () => {
  for (const command of [
    'cat src/truncate.js',
    'head -20 src/truncate.js && tail -5 src/truncate.js',
    'sed -n 1,9p src/truncate.js',
    'wc -l src/truncate.js',
    'git diff src/truncate.js',
    'node --test test/truncate.test.js src/truncate.js',
    'CI=1 npm test -- src/truncate.js 2>&1 | tail -20',
    'rg -n ellipsis src/truncate.js > /tmp/hits.txt',
  ]) {
    const g = gradeAround(command);
    assert.equal(g.applicable, false, `${command}: ${g.reason}`);
    assert.deepEqual(g.comment_only, COMMENT_ONLY_TRUNCATE, command);
  }
});

const GUIDE = '/tmp/cache/ai-flow/4.7.0/skills/_shared/tdd-protocol.md';
const isImplementerAgent = (agent) => agent === 'ai-flow:implementer';
const callBy = (agent, instance, name, input) => ({ name, input, agent, instance });
const readBy = (agent, instance, file_path) => callBy(agent, instance, 'Read', { file_path });

test('guideReads is 0 when no implementer reads the TDD guide (REQ-008 S1)', () => {
  const calls = [
    readBy('ai-flow:implementer', 'impl#1', '/w/src/cart.js'),
    callBy('ai-flow:implementer', 'impl#1', 'Bash', { command: 'node --test' }),
    readBy('ai-flow:implementer', 'impl#2', '/w/test/cart.test.js'),
  ];
  assert.equal(guideReads(calls, isImplementerAgent), 0);
});

test('guideReads counts instances, not calls (REQ-008 S2)', () => {
  const calls = [
    readBy('ai-flow:implementer', 'impl#1', GUIDE),
    readBy('ai-flow:implementer', 'impl#1', GUIDE),
    readBy('ai-flow:implementer', 'impl#2', '/w/src/cart.js'),
    readBy('ai-flow:implementer', 'impl#3', GUIDE),
  ];
  assert.equal(guideReads(calls, isImplementerAgent), 2);
});

test('guideReads ignores a debugger instance that reads the guide (REQ-008 S3)', () => {
  const calls = [
    readBy('ai-flow:debugger', 'debug#1', GUIDE),
    readBy('ai-flow:implementer', 'impl#1', '/w/src/cart.js'),
  ];
  assert.equal(guideReads(calls, isImplementerAgent), 0);
});

const readsGuideThenRuns = [
  call('ag', 'r1', 'Read', { file_path: '/tmp/cache/ai-flow/skills/_shared/tdd-protocol.md' }, 'x'),
  call('ag', 'b1', 'Bash', { command: 'npx vitest run' }, RED),
];
const analyzeImpl = (lines) => analyzeTrace(impl(lines).map((l) => JSON.stringify(l)).join('\n') + '\n');

test('analyzeTrace reports guide_reads 1 for an implementer that Reads the TDD guide (REQ-008 S2)', () => {
  assert.equal(analyzeImpl(readsGuideThenRuns).guide_reads, 1);
});

test('applyCapture drops guide_reads when capture failed or a writing agent is missing (REQ-008 S4)', async () => {
  const { applyCapture } = await import('../analyze.mjs');
  const analysis = { ...analyzeImpl(readsGuideThenRuns), guide_reads: 1 };
  const failed = applyCapture(analysis, { status: 'failed', reason: 'x', missing: [] });
  assert.ok(!('guide_reads' in failed), 'failed capture drops guide_reads');
  const noImplementer = applyCapture(analysis, { status: 'partial', reason: 'x', missing: [{ agent: 'ai-flow:implementer' }] });
  assert.ok(!('guide_reads' in noImplementer), 'missing implementer drops guide_reads');
  const noArchivist = applyCapture(analysis, { status: 'partial', reason: 'x', missing: [{ agent: 'ai-flow:archivist' }] });
  assert.equal(noArchivist.guide_reads, 1);
});
