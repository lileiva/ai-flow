// Docs truthfulness: README, orchestrator table and manifests agree with the shipped plugin (REQ-011, REQ-020).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { PLUGIN_ROOT, REPO_ROOT, extractHookEngramUrl, findBarePrefixes, listRuntimeMd } from '../lib/plugin-files.mjs';
import { overclaimProblems, preconditionProblems } from '../lib/qa-claims.mjs';

const readRepo = (rel) => fs.readFileSync(path.join(REPO_ROOT, rel), 'utf8');
const readPlugin = (rel) => fs.readFileSync(path.join(PLUGIN_ROOT, rel), 'utf8');

test('README and hook are readable; the hook names an engram URL', () => {
  assert.ok(readRepo('README.md').length > 0);
  assert.match(extractHookEngramUrl(readPlugin('hooks/session-start')), /^https:\/\/github\.com\/\S+engram$/);
});

// ---- engram is a separate install, not bundled (REQ-011 S1, S2) ----

const urlsIn = (text) => (text.match(/https?:\/\/[^\s)>"'`]+/g) ?? []).map((u) => u.replace(/[.,;:]+$/, ''));

/** Problems with what a README says about engram, given the URL the hook tells users to install from. */
function engramClaimProblems(readme, hookUrl) {
  const problems = [];
  readme.split('\n').forEach((l, i) => {
    if (/engram/i.test(l) && /bundl/i.test(l)) problems.push(`line ${i + 1}: claims engram is bundled`);
    if (/\.mcp\.json/.test(l) && /engram/i.test(l) && !/empty/i.test(l)) problems.push(`line ${i + 1}: claims .mcp.json configures engram`);
  });
  if (!readme.includes(hookUrl)) problems.push(`missing the hook's engram URL ${hookUrl}`);
  for (const u of urlsIn(readme).filter((u) => /engram/i.test(u) && u !== hookUrl)) problems.push(`other engram URL ${u}`);
  return problems;
}

const hookUrl = () => extractHookEngramUrl(readPlugin('hooks/session-start'));

test('README: engram is a separate install at the hook URL, not bundled via .mcp.json', () => {
  assert.deepEqual(engramClaimProblems(readRepo('README.md'), hookUrl()), []);
});

test('.mcp.json declares no MCP servers (so nothing is bundled)', () => {
  assert.deepEqual(JSON.parse(readPlugin('.mcp.json')).mcpServers, {});
});

test('negative: a README claiming engram is bundled via .mcp.json is flagged', () => {
  const url = 'https://github.com/gentleman-programming/engram';
  const bad = `- [Engram](${url}) for persistence (bundled via \`.mcp.json\`)\n`;
  assert.deepEqual(engramClaimProblems(bad, url), ['line 1: claims engram is bundled', 'line 1: claims .mcp.json configures engram']);
});

test('negative: a README pointing at another engram repo is flagged', () => {
  const url = 'https://github.com/gentleman-programming/engram';
  const bad = `Install [engram](https://github.com/anthropics/engram), see also ${url}.\n`;
  assert.deepEqual(engramClaimProblems(bad, url), ['other engram URL https://github.com/anthropics/engram']);
});

// ---- peer dependency guidance lives outside the core (REQ-017 S4) ----

/** The first "### Prerequisites" subsection of a README (the install prerequisites). */
const prerequisitesOf = (readme) => readme.match(/^### Prerequisites\n([\s\S]*?)(?=^#{1,3} )/m)?.[1] ?? '';

/** Companions a README Prerequisites section or the SessionStart hook does not name with an install hint. */
export function peerGuidanceProblems(readme, hook) {
  const p = [];
  const prereq = prerequisitesOf(readme);
  for (const name of ['engram', 'superpowers']) {
    const line = prereq.split('\n').find((l) => l.toLowerCase().includes(name));
    if (!line) p.push(`README Prerequisites lacks ${name}`);
    else if (!/optional/i.test(line)) p.push(`README Prerequisites does not mark ${name} optional`);
  }
  if (!/claude plugin add superpowers/.test(hook)) p.push('hook lacks the superpowers install hint');
  if (!/Install from: https:\/\/\S+engram/.test(hook)) p.push('hook lacks the engram install hint');
  return p;
}

test('README Prerequisites and the SessionStart hook name engram and superpowers as optional companions (REQ-017 S4)', () => {
  assert.deepEqual(peerGuidanceProblems(readRepo('README.md'), readPlugin('hooks/session-start')), []);
});

// ---- the initializer writes .ai-flow.json, so it is not labelled read-only (REQ-011 S4, REQ-020 S1) ----

/** Problems with the initializer row of a markdown agents table. */
function initializerRowProblems(text) {
  const row = text.split('\n').find((l) => /^\|/.test(l) && /`initializer`/.test(l));
  if (!row) return ['no initializer row'];
  const problems = [];
  if (/read-only/i.test(row)) problems.push('initializer labelled Read-only');
  if (!/Writes `\.ai-flow\.json`/.test(row)) problems.push('initializer row does not say it writes `.ai-flow.json`');
  return problems;
}

for (const [label, read] of [['README.md', () => readRepo('README.md')], ['skills/using-ai-flow/SKILL.md', () => readPlugin('skills/using-ai-flow/SKILL.md')]]) {
  test(`${label}: initializer row says it writes .ai-flow.json and is not Read-only`, () => {
    assert.deepEqual(initializerRowProblems(read()), []);
  });
}

test('negative: an initializer row labelled Read-only is flagged', () => {
  assert.deepEqual(initializerRowProblems('| `initializer` | 0 | Read-only | Detects stack |\n'), [
    'initializer labelled Read-only',
    'initializer row does not say it writes `.ai-flow.json`',
  ]);
});

// ---- README uses canonical /ai-flow:flow-* commands (REQ-006 S1, REQ-018 S1) ----

test('README has no bare /flow- command', () => {
  assert.deepEqual(findBarePrefixes(readRepo('README.md')), []);
});

// ---- README Project Structure tree matches the shipped plugin (REQ-011 S3, REQ-020 S1) ----

/** The text of a markdown section, from its `## ` heading to the next `## ` heading. */
function mdSection(text, heading) {
  const start = text.indexOf(`\n## ${heading}\n`);
  if (start < 0) return '';
  const next = text.indexOf('\n## ', start + 1);
  return text.slice(start, next < 0 ? undefined : next);
}

const firstFence = (text, lang = '') => new RegExp('```' + lang + '\\n([\\s\\S]*?)```').exec(text)?.[1] ?? '';

/** Repo-relative paths of a 2-space-indented tree ("dir/" entries nest, "# ..." comments ignored). */
function parseTree(tree) {
  const stack = [];
  const paths = [];
  for (const line of tree.split('\n')) {
    const m = /^( *)([^\s#][^\s]*)/.exec(line);
    if (!m) continue;
    const depth = m[1].length / 2;
    stack.length = depth;
    const full = [...stack, m[2]].join('').replace(/\/$/, '');
    paths.push(full);
    if (m[2].endsWith('/')) stack.push(m[2]);
  }
  return paths;
}

const TREE_REQUIRED_EXTRA = [
  'plugins/ai-flow/tests/run.sh', 'plugins/ai-flow/tests/structure', 'plugins/ai-flow/evals', 'plugins/ai-flow/.mcp.json', 'plugins/ai-flow/.claude-plugin/plugin.json',
  'plugins/ai-flow/evals/cases/f-e2e-regression-trap-wordcount', 'plugins/ai-flow/evals/cases/g-e2e-change-truncate-ellipsis',
  'plugins/ai-flow/evals/cases/h-phase-qa-verify-seeded',
];
const TREE_FORBIDDEN = /skill-sync|(^|\/)scripts(\/|$)|sync\.sh/;

/** Problems with a README tree, given the files that must be shown and a path-exists predicate. */
function treeProblems(tree, required, exists) {
  const paths = parseTree(tree);
  return [
    ...paths.filter((p) => !exists(p)).map((p) => `listed but missing: ${p}`),
    ...paths.filter((p) => TREE_FORBIDDEN.test(p)).map((p) => `retired path listed: ${p}`),
    ...required.filter((r) => !paths.includes(r)).map((r) => `not listed: ${r}`),
  ];
}

const shippedRuntime = () => [
  ...listRuntimeMd(),
  'hooks/hooks.json', 'hooks/run-hook.cmd', 'hooks/session-start',
].map((f) => `plugins/ai-flow/${f}`);
const existsInRepo = (p) => fs.existsSync(path.join(REPO_ROOT, p));
const readmeTree = () => firstFence(mdSection(readRepo('README.md'), 'Project Structure'));

test('README Project Structure tree lists every shipped runtime file, tests and evals, and nothing retired or missing', () => {
  assert.deepEqual(treeProblems(readmeTree(), [...shippedRuntime(), ...TREE_REQUIRED_EXTRA], existsInRepo), []);
});

test('negative: a tree listing skill-sync/ is flagged', () => {
  const tree = 'plugins/ai-flow/\n  skills/\n    skill-sync/SKILL.md   # retired\n';
  assert.deepEqual(treeProblems(tree, [], () => true), ['retired path listed: plugins/ai-flow/skills/skill-sync/SKILL.md']);
});

test('negative: a README tree without regression-watch.md is flagged (REQ-030 S3)', () => {
  const tree = readmeTree();
  const withoutWatchDoc = tree.split('\n').filter((line) => !/^\s*regression-watch\.md\b/.test(line)).join('\n');
  assert.notEqual(withoutWatchDoc, tree, 'the README tree has no regression-watch.md line to remove');
  assert.deepEqual(treeProblems(withoutWatchDoc, [...shippedRuntime(), ...TREE_REQUIRED_EXTRA], existsInRepo),
    ['not listed: plugins/ai-flow/skills/_shared/regression-watch.md']);
});

test('negative: a README tree without case h is flagged (REQ-042 S2)', () => {
  const tree = readmeTree();
  const withoutCaseH = tree.split('\n').filter((line) => !/^\s*h-phase-qa-verify-seeded\//.test(line)).join('\n');
  assert.notEqual(withoutCaseH, tree, 'the README tree has no case h line to remove');
  assert.deepEqual(treeProblems(withoutCaseH, [...shippedRuntime(), ...TREE_REQUIRED_EXTRA], existsInRepo),
    ['not listed: plugins/ai-flow/evals/cases/h-phase-qa-verify-seeded']);
});

test('negative: a README tree without qa-verification.md is flagged (REQ-042 S2)', () => {
  const tree = readmeTree();
  const withoutQaDoc = tree.split('\n').filter((line) => !/^\s*qa-verification\.md\b/.test(line)).join('\n');
  assert.notEqual(withoutQaDoc, tree, 'the README tree has no qa-verification.md line to remove');
  assert.deepEqual(treeProblems(withoutQaDoc, [...shippedRuntime(), ...TREE_REQUIRED_EXTRA], existsInRepo),
    ['not listed: plugins/ai-flow/skills/_shared/qa-verification.md']);
});

// ---- README covers the qa-verify phase and its environment preconditions (REQ-042, REQ-054) ----

const QA_SUBSECTION = /^### QA verification$/;

/** The `### QA verification` subsection, up to the next heading of level 3 or higher. */
function qaSubsection(text) {
  const lines = text.split('\n');
  const start = lines.findIndex((l) => QA_SUBSECTION.test(l));
  if (start < 0) return '';
  const end = lines.findIndex((l, i) => i > start && /^#{1,3}\s/.test(l));
  return lines.slice(start, end < 0 ? undefined : end).join('\n');
}

const tableRows = (text) => text.split('\n').filter((l) => /^\|/.test(l)).slice(2);

/** Problems with how a README presents the qa-verify phase. */
function readmeQaProblems(readme) {
  const p = [];
  if (!/^\| `flow-qa-verify` \|/m.test(mdSection(readme, 'Skills'))) p.push('README Skills table lacks flow-qa-verify');
  if (!mdSection(readme, 'Quick Start').includes('/ai-flow:flow-qa-verify')) p.push('README Quick Start lacks /ai-flow:flow-qa-verify');
  const agentRow = mdSection(readme, 'Agents').split('\n').find((l) => l.startsWith('| `qa-verifier` |')) ?? '';
  if (!agentRow) p.push('README Agents table lacks qa-verifier');
  else if (/read-only|\|\s*Full\s*\|/i.test(agentRow)) p.push('README qa-verifier row is labelled Read-only or Full');
  const dag = mdSection(readme, 'DAG');
  if (!firstFence(dag).includes('qa-verify')) p.push('README DAG lacks qa-verify');
  if (!/qaVerify/.test(dag)) p.push('README DAG does not say qa-verify needs qaVerify');
  const gates = tableRows(mdSection(readme, 'Human Review Gates')).length;
  if (gates !== 5) p.push(`README gates table has ${gates} rows, not 5`);
  if (!qaSubsection(readme)) p.push('README has no QA environment preconditions');
  return p;
}

const readme = () => readRepo('README.md');

test('README covers qa-verify: Skills row, Quick Start, qa-verifier agent row (not Read-only, not Full), DAG with the condition, five gates, tree entries incl. coordinating-qa (REQ-042 S1)', () => {
  assert.deepEqual(readmeQaProblems(readme()), []);
  const tree = parseTree(readmeTree());
  for (const f of ['agents/qa-verifier.md', 'skills/flow-qa-verify/SKILL.md', 'skills/coordinating-qa/SKILL.md', 'skills/_shared/qa-verification.md']) {
    assert.ok(tree.includes(`plugins/ai-flow/${f}`), `README tree lacks ${f}`);
  }
});

/** Isolation overclaims and missing preconditions in a README, prefixed by where they are. */
function readmeIsolationProblems(text) {
  const qa = qaSubsection(text);
  return [
    ...overclaimProblems(text).map((s) => `README ${s}`),
    ...(qa ? preconditionProblems(qa) : ['README has no QA environment preconditions']),
  ];
}

test('README and runtime md never claim the plugin guarantees prod isolation; README names QA-only credentials and an egress allowlist as preconditions (REQ-054 S1, S2)', () => {
  assert.deepEqual(readmeIsolationProblems(readme()), []);
  assert.deepEqual(listRuntimeMd().flatMap((f) => overclaimProblems(readPlugin(f)).map((s) => `${f} ${s}`)), []);
});

test('negative: a README without the QA preconditions or with an isolation guarantee is flagged (REQ-054)', () => {
  const text = readme();
  const qa = qaSubsection(text);
  assert.ok(qa, 'the README has no QA verification subsection to remove');
  assert.deepEqual(readmeIsolationProblems(text.replace(qa, '')), ['README has no QA environment preconditions']);
  assert.deepEqual(readmeQaProblems(text.replace(qa, '')), ['README has no QA environment preconditions']);
  const claim = 'The plugin guarantees isolation from prod.';
  const boasting = `${text}\n${claim}`;
  assert.deepEqual(readmeIsolationProblems(boasting), [`README line ${boasting.split('\n').length}: ${claim}`]);
});

// ---- README relative links resolve (REQ-004 S1) ----

const relativeLinks = (text) => [...text.matchAll(/\]\(([^)\s]+)\)/g)].map((m) => m[1])
  .filter((u) => !/^(https?:|mailto:|#)/.test(u)).map((u) => u.replace(/#.*$/, ''));

test('every relative markdown link in README resolves to a repo file', () => {
  assert.deepEqual(relativeLinks(readRepo('README.md')).filter((u) => !existsInRepo(u)), []);
});

// ---- .ai-flow.json schema: documented, written by the initializer, read by the guide (REQ-025, REQ-014 S6) ----

/**
 * Agent, skill and command names, read from the plugin tree. Not the README example: filtering by it
 * would hide an undocumented key from the parity test.
 */
function pluginComponentNames() {
  const entries = (dir) => fs.readdirSync(path.join(PLUGIN_ROOT, dir), { withFileTypes: true });
  const mdBasenames = (dir) => entries(dir).filter((e) => e.isFile() && e.name.endsWith('.md')).map((e) => e.name.slice(0, -3));
  const skillDirs = entries('skills').filter((e) => e.isDirectory()).map((e) => e.name);
  return new Set([...mdBasenames('agents'), ...skillDirs, ...mdBasenames('commands')]);
}

/** Backticked keys that runtime md says it reads from `.ai-flow.json` (same line; table rows name agents, not keys). */
function aiFlowJsonKeysRead(files, readFile, componentNames = pluginComponentNames()) {
  const keys = new Set();
  for (const f of files) {
    for (const line of readFile(f).split('\n').filter((l) => l.includes('`.ai-flow.json`') && !/^\s*\|/.test(l))) {
      for (const [, k] of line.matchAll(/`([A-Za-z][A-Za-z0-9_]*)`/g)) if (!componentNames.has(k)) keys.add(k);
    }
  }
  return [...keys].sort();
}

const readmeConfigExample = () => JSON.parse(firstFence(mdSection(readRepo('README.md'), 'Configuration'), 'json'));
const initializerExample = () => JSON.parse(firstFence(mdSection(readPlugin('agents/initializer.md'), '`.ai-flow.json` Configuration'), 'json'));

test('runtime md reads at least testRunner from .ai-flow.json', () => {
  assert.ok(aiFlowJsonKeysRead(listRuntimeMd(), readPlugin).includes('testRunner'));
});

/** Keys whose values differ between two .ai-flow.json examples. */
const exampleParityProblems = (a, b) =>
  [...new Set([...Object.keys(a), ...Object.keys(b)])].filter((k) => JSON.stringify(a[k]) !== JSON.stringify(b[k])).sort();

test('README and initializer.md show the same .ai-flow.json example', () => {
  assert.deepEqual(exampleParityProblems(readmeConfigExample(), initializerExample()), []);
});

test('negative: a README example whose relatedTestsCommand differs from initializer.md is flagged (REQ-018 S3)', () => {
  const readmeCopy = { ...readmeConfigExample(), relatedTestsCommand: 'npx jest --findRelatedTests' };
  assert.deepEqual(exampleParityProblems(readmeCopy, initializerExample()), ['relatedTestsCommand']);
});

/** Keys read by runtime md that the documented example omits. */
const undocumentedKeys = (example, keysRead) => keysRead.filter((k) => !(k in example));

test('every key runtime md reads from .ai-flow.json is in the README example', () => {
  assert.deepEqual(undocumentedKeys(readmeConfigExample(), aiFlowJsonKeysRead(listRuntimeMd(), readPlugin)), []);
});

const oneLine = (line) => [['x.md'], () => line];

test('an agent, skill or command name on a .ai-flow.json line is not a key; a real key is (REQ-022 S1)', () => {
  const [files, readFile] = oneLine('The `verifier` reads `qaVerify` from `.ai-flow.json`');
  assert.deepEqual(aiFlowJsonKeysRead(files, readFile), ['qaVerify']);
  assert.deepEqual(aiFlowJsonKeysRead(...oneLine('The `implementer` and `debugger` read `testRunner` from `.ai-flow.json`')), ['testRunner']);
});

test('keys read from .ai-flow.json include testRunner, relatedTestsCommand and qaVerify (REQ-022 S2)', () => {
  const keys = aiFlowJsonKeysRead(listRuntimeMd(), readPlugin);
  for (const k of ['testRunner', 'relatedTestsCommand', 'qaVerify']) assert.ok(keys.includes(k), `${k} not read`);
});

test('negative: an undocumented zqSyntheticKey read from .ai-flow.json is reported by the parity check (REQ-022 S3)', () => {
  const keysRead = aiFlowJsonKeysRead(...oneLine('The `verifier` reads `zqSyntheticKey` from `.ai-flow.json`'));
  assert.deepEqual(undocumentedKeys(readmeConfigExample(), keysRead), ['zqSyntheticKey']);
});

test('negative: a README example without qaVerify fails the parity test (REQ-023 S2)', () => {
  const { qaVerify, ...readmeCopy } = readmeConfigExample();
  assert.ok(qaVerify, 'the README example has no qaVerify to remove');
  assert.deepEqual(exampleParityProblems(readmeCopy, initializerExample()), ['qaVerify']);
});

/** Problems with the README key table's qaVerify row. */
function readmeKeyTableProblems(configSection) {
  const row = configSection.split('\n').find((l) => l.startsWith('| `qaVerify` |')) ?? '';
  const p = [];
  if (!row) p.push('key table lacks qaVerify');
  if (!row.includes('`qaVerify.map`')) p.push('key table lacks qaVerify.map');
  if (!/`qaVerify\.maxRounds`[^|]*default 2/.test(row)) p.push('key table lacks qaVerify.maxRounds default 2');
  return p;
}

test('README key table documents qaVerify, qaVerify.map and qaVerify.maxRounds (default 2) (REQ-021 S1)', () => {
  assert.deepEqual(readmeKeyTableProblems(mdSection(readRepo('README.md'), 'Configuration')), []);
});

test('negative: an example without testRunner is flagged', () => {
  assert.deepEqual(undocumentedKeys({}, ['testRunner']), ['testRunner']);
});

test('initializer writes the detected test command to testRunner and omits it when none is detected', () => {
  const t = readPlugin('agents/initializer.md');
  assert.match(t, /`testRunner`/);
  assert.match(t, /omit[^.\n]*`?testRunner`?[^.\n]*(no|nothing)[^.\n]*detected|(no|nothing)[^.\n]*detected[^.\n]*omit/i);
  assert.match(t, /already exists[^.\n]*(add|adds) only (the )?missing keys/i);
});

// ---- SessionStart gap is documented as fixed (REQ-020 S2) ----

for (const [label, read] of [['README.md Evals', () => mdSection(readRepo('README.md'), 'Evals')], ['evals/README.md', () => readPlugin('evals/README.md')]]) {
  test(`${label} known gaps say the exit-126 hook gap is fixed in 4.0.0-alpha.2`, () => {
    const gap = read().split('\n').find((l) => /126/.test(l)) ?? '';
    assert.match(gap, /fixed in 4\.0\.0-alpha\.2/);
  });
}

test('README Hooks section describes the SessionStart hook', () => {
  assert.match(mdSection(readRepo('README.md'), 'Hooks'), /SessionStart[\s\S]*using-ai-flow/);
});

// ---- Release: versions agree, dependencies decision ----

const RELEASE = '4.10.0';
const readJsonRepo = (rel) => JSON.parse(readRepo(rel));
const topChangelogHeading = (text) => /^## \[([^\]]+)\][^\n]*$/m.exec(text)?.[0] ?? '';

/** Problems with the release versions: plugin.json, marketplace (metadata + ai-flow entry) and the CHANGELOG top heading. */
function releaseVersionProblems(plugin, market, changelog, expected) {
  const problems = [];
  const entry = market.plugins?.find((p) => p.name === 'ai-flow');
  const versions = [['plugin.json version', plugin.version], ['marketplace metadata.version', market.metadata?.version], ['marketplace plugins[ai-flow].version', entry?.version]];
  for (const [what, v] of versions) if (v !== expected) problems.push(`${what} is '${v}', expected '${expected}'`);
  const top = topChangelogHeading(changelog);
  if (!top.startsWith(`## [${plugin.version}]`)) problems.push(`CHANGELOG top heading '${top}' is not plugin.json '${plugin.version}'`);
  if (/draft/i.test(top)) problems.push(`CHANGELOG top heading '${top}' is still a draft`);
  return problems;
}

test('plugin.json, marketplace and the CHANGELOG top heading are all 4.10.0 (not a draft)', () => {
  const plugin = readJsonRepo('plugins/ai-flow/.claude-plugin/plugin.json');
  const market = readJsonRepo('.claude-plugin/marketplace.json');
  assert.deepEqual(releaseVersionProblems(plugin, market, readRepo('CHANGELOG.md'), RELEASE), []);
});

test('negative: a marketplace still on 4.0.0-alpha.1 is flagged naming both values', () => {
  const problems = releaseVersionProblems({ version: RELEASE }, { metadata: { version: '4.0.0-alpha.1' }, plugins: [{ name: 'ai-flow', version: RELEASE }] }, `## [${RELEASE}] - x\n`, RELEASE);
  assert.equal(problems.length, 1);
  assert.match(problems[0], /4\.0\.0-alpha\.1/);
  assert.ok(problems[0].includes(`'${RELEASE}'`));
});

test('negative: a draft CHANGELOG top heading is flagged', () => {
  const problems = releaseVersionProblems({ version: RELEASE }, { metadata: { version: RELEASE }, plugins: [{ name: 'ai-flow', version: RELEASE }] }, `## [${RELEASE}] - unreleased (draft)\n`, RELEASE);
  assert.deepEqual(problems, [`CHANGELOG top heading '## [${RELEASE}] - unreleased (draft)' is still a draft`]);
});

/** Decision D-3: no `dependencies`, or a complete declaration of both optional companions. */
function dependencyProblems(plugin) {
  if (!('dependencies' in plugin)) return [];
  const names = JSON.stringify(plugin.dependencies);
  return ['engram', 'superpowers'].filter((n) => !names.includes(n)).map((n) => `dependencies declared without ${n}`);
}

test('plugin.json declares no dependencies (engram and superpowers are optional; the hook detects them)', () => {
  assert.deepEqual(dependencyProblems(readJsonRepo('plugins/ai-flow/.claude-plugin/plugin.json')), []);
  assert.ok(!('dependencies' in readJsonRepo('plugins/ai-flow/.claude-plugin/plugin.json')), 'decision D-3: none declared');
});

test('negative: a plugin.json declaring only superpowers is flagged', () => {
  assert.deepEqual(dependencyProblems({ dependencies: ['superpowers@claude-plugins-official'] }), ['dependencies declared without engram']);
});
