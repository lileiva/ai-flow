// Single-source and contract checks for plugin runtime markdown (REQ-003 S2/S3, REQ-026).
//
// LEGACY-COVERAGE: every assertion of the retired grep scripts tests/test_batch{1,2,4}.sh, and where it went.
// (test_batch3_skill_sync.sh tested skill-sync only; it is retired with skill-sync in Task 1.4, REQ-027.)
// kept     = ported here as a contract test (named)       replaced = covered by another, stronger test (named)
// dropped  = intentionally not ported (reason)
//
// | legacy assertion                                                   | fate     | where / why |
// |--------------------------------------------------------------------|----------|-------------|
// | b1 REQ-010-S1 using-ai-flow: Instruction Priority                  | kept     | 'required sections: skills/using-ai-flow/SKILL.md' |
// | b1 REQ-010-S1 using-ai-flow: Flow Commands                         | kept     | same |
// | b1 REQ-010-S1 using-ai-flow: Command -> Agent Mapping              | kept     | same |
// | b1 REQ-010-S1 using-ai-flow: Dependency Graph                      | kept     | same |
// | b1 REQ-010-S1 using-ai-flow: Auto-invoke                           | dropped  | 4.9.0 D3 trim; homes: coordinator protocol / session-start hook + README (REQ-017) |
// | b1 REQ-010-S1 using-ai-flow: Orchestrator Rules                    | kept     | 'required sections: skills/using-ai-flow/SKILL.md' (Coordinator protocol) |
// | b1 REQ-010-S1 using-ai-flow: Peer Dependencies                     | dropped  | 4.9.0 D3 trim; homes: coordinator protocol / session-start hook + README (REQ-017) |
// | b1 REQ-010-S2 using-ai-flow: SUBAGENT-STOP guard                   | kept     | 'using-ai-flow keeps the SUBAGENT-STOP guard' |
// | b1 REQ-010-S3 using-ai-flow mentions "agents/orchestrator.md"      | replaced | Task 2.5: names `ai-flow:orchestrator` (path refs are now forbidden, REQ-005) |
// | b1 REQ-010 metadata scope:                                         | dropped  | skill-sync retired (REQ-027); keys stay, B3 decides (decision 5) |
// | b1 REQ-010 metadata auto_invoke:                                   | dropped  | same |
// | b1 REQ-005-S1 hooks.json valid JSON                                | replaced | hook.test.mjs 'hooks.json registers run-hook.cmd session-start ...' (JSON.parse) |
// | b1 REQ-005-S1 SessionStart matcher + run-hook.cmd session-start    | replaced | same |
// | b1 REQ-005-S2 hooks.json has a hooks key                           | replaced | same |
// | b1 REQ-004 run-hook.cmd exists                                     | replaced | hook.test.mjs 'run-hook.cmd and session-start are executable in the git index' |
// | b1 REQ-004 run-hook.cmd CMDBLOCK                                   | kept     | 'run-hook.cmd is a cmd/bash polyglot ...' |
// | b1 REQ-004 run-hook.cmd exec bash                                  | kept     | same |
// | b1 REQ-004 run-hook.cmd Git Bash detection                         | kept     | same |
// | b1 REQ-004-S1 run-hook.cmd output == direct session-start output   | kept     | 'run-hook.cmd session-start output equals running session-start directly' |
// | b1 REQ-009 persistence-contract: none fallback mode                | kept     | 'required sections: skills/_shared/persistence-contract.md' (Fallback Mode: `none` heading, now a pointer) |
// | b1 REQ-009-S3 persistence-contract: inline artifacts               | kept     | 'engram fallback protocol: ...' (on engram-fallback.md since Task 3.3, REQ-009) |
// | b1 REQ-009-S4 persistence-contract: recommends installing engram   | kept     | same |
// | b1 REQ-009 persistence-contract: Artifact Store Mode section       | kept     | 'required sections: skills/_shared/persistence-contract.md' |
// | b1 REQ-009 persistence-contract: skip mem_* calls                  | kept     | 'engram fallback protocol: ...' |
// | b1 REQ-009 persistence-contract: multi-session limitation          | kept     | same |
// | b1 REQ-018-S1 engram-convention: Brainstorm row                    | replaced | 'topic keys: ...' (every tracked artifact has a convention row) |
// | b1 REQ-018-S1 engram-convention: flow/{change-name}/brainstorm     | replaced | same |
// | b1 REQ-018-S1 engram-convention: flow/auth-system/brainstorm       | kept     | 'engram-convention rows give an example per topic key' |
// | b1 REQ-018-S2 engram-convention: all existing rows                 | replaced | 'topic keys: ...' |
// | b2 REQ-006 S1 explorer: AskUserQuestion                            | kept     | 'explorer keeps its interactive discovery loop' |
// | b2 REQ-006 S1 explorer: Interactive Requirements Gathering         | kept     | 'required sections: agents/explorer.md' |
// | b2 REQ-006 S2 explorer: Readiness Gate                             | kept     | same |
// | b2 REQ-006 S2 explorer: "Ready to proceed"                         | kept     | 'explorer keeps its interactive discovery loop' |
// | b2 REQ-006 S2 explorer: "refine"                                   | dropped  | substring of "Refinement Round" (kept as a heading) |
// | b2 REQ-006 S3 explorer: Refinement Round                           | kept     | 'required sections: agents/explorer.md' |
// | b2 REQ-006 S3 explorer: "follow-up"                                | kept     | 'explorer keeps its interactive discovery loop' |
// | b2 REQ-006 S4 explorer: "3" (max rounds)                           | replaced | 'explorer keeps its interactive discovery loop' (/3 (refinement )?rounds/), the old grep matched any "3" |
// | b2 REQ-006 S5 explorer: "readiness"                                | dropped  | implied by the Readiness Gate heading |
// | b2 REQ-007 S1 explorer: flow/{change-name}/brainstorm              | replaced | 'topic keys: ...' (producer mentions its key) |
// | b2 REQ-007 S1 explorer: "refined problem statement"                | kept     | 'explorer keeps its interactive discovery loop' |
// | b2 REQ-007 S2 explorer: "brainstorm"                               | replaced | 'topic keys: ...' |
// | b2 REQ-007 explorer return contract mentions brainstorm            | replaced | same (the old grep did not look at the return contract) |
// | b2 REQ-019 S1 flow-explore: iterative                              | kept     | 'flow-explore summarizes the iterative discovery loop' |
// | b2 REQ-019 S1 flow-explore: refinement                             | kept     | same |
// | b2 REQ-019 S1 flow-explore: readiness                              | kept     | same |
// | b2 REQ-019 S1 flow-explore: brainstorm                             | kept     | same |
// | b2 REQ-019 S2 flow-explore: "explorer"                             | kept     | 'phase skill names its agent: flow-explore' (Task 2.3 tightens to ai-flow:explorer) |
// | b2 REQ-019 S2 flow-explore: "agents/explorer.md"                   | replaced | Task 2.3: agent named, file paths forbidden (REQ-005, REQ-019) |
// | b2 REQ-012 S1 proposer: flow/{change-name}/brainstorm              | replaced | 'topic keys: ...' (consumer table row) + 'proposer treats the brainstorm as optional' |
// | b2 REQ-012 S1 proposer: OPTIONAL                                   | kept     | 'proposer treats the brainstorm as optional' |
// | b2 REQ-012 S2 proposer: "not found"                                | kept     | same |
// | b2 REQ-008 S1 orchestrator: Skill Creation Detection               | replaced | 'orchestrator suggests (never forces) skill creation' (archivist Retro since 4.9.0, REQ-025; heading dropped from the core, REQ-017) |
// | b2 REQ-008 S1 orchestrator: "reusable pattern"                     | kept     | 'orchestrator suggests (never forces) skill creation' (archivist Retro since 4.9.0, REQ-025) |
// | b2 REQ-008 S3 orchestrator: skill-creator                          | kept     | same (archivist Retro) |
// | b2 REQ-008 S4 orchestrator: "suggest"                              | kept     | same (archivist Retro) |
// | b2 REQ-011 S1 x9 agents: engram fallback note                      | replaced | 'engram fallback pointer: agents/<x>.md ...' (all 11 agents, one shared file, REQ-009) |
// | b2 REQ-007 orchestrator: "brainstorm" (x2)                         | replaced | 'topic keys: ...' (Artifact Tracking row) |
// | b4 implementer: superpowers:test-driven-development                | dropped  | inverted in Task 4.3 (TDD guide is the single TDD source, decision 1) |
// | b4 implementer/debugger/verifier/explorer/orchestrator: Ecosystem Enhancement (x5) | kept | 'ecosystem enhancement: agents/<x>.md ...' |
// | b4 debugger: superpowers:systematic-debugging                      | kept     | same |
// | b4 verifier: superpowers:verification-before-completion            | kept     | same |
// | b4 explorer: superpowers:brainstorming                             | kept     | same |
// | b4 orchestrator: superpowers:dispatching-parallel-agents           | kept     | same |
// | b4 implementer: tdd-protocol.md reference                          | replaced | references.test.mjs 'implementer.md reads the TDD guide via ${CLAUDE_PLUGIN_ROOT}' |
// | b4 debugger: Root Cause Investigation                              | kept     | 'required sections: agents/debugger.md' |
// | b4 verifier: "Iron Law"                                            | dropped  | asserting coercion phrases is retired (REQ-026 S3); B4 rewrites verifier prose |
// | b4 explorer: AskUserQuestion                                       | kept     | 'explorer keeps its interactive discovery loop' |
// | b4 x5 Ecosystem Enhancement has a fallback clause                  | kept     | 'ecosystem enhancement: agents/<x>.md ...' |
// | b4 orchestrator: Identity Inheritance                              | kept     | 'orchestrator identity inheritance is a conditional AGENTS.md overlay' |
// | b4 orchestrator: AGENTS.md                                         | kept     | same |
// | b4 orchestrator: Identity Inheritance conditional                  | kept     | same |
// | b4 orchestrator: Identity Inheritance is an overlay                | kept     | same |
// | b4 orchestrator: worktree                                          | kept     | 'orchestrator suggests worktrees as optional ...' |
// | b4 orchestrator: superpowers:using-git-worktrees                   | kept     | same |
// | b4 orchestrator: git worktree add fallback                         | kept     | same |
// | b4 orchestrator: worktree is optional                              | kept     | same |
// | b4 every skill: metadata.scope (per skill + total)                 | dropped  | skill-sync retired (REQ-027); keys kept for B3 (decision 5) |
// | b4 every skill: metadata.auto_invoke (per skill + total)           | dropped  | same |
// | b4 skill count >= 12                                               | dropped  | 11 after skill-sync; frontmatter.test.mjs checks every skill dir |
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { PLUGIN_ROOT, loadPhaseMap, listRuntimeMd, extractReadRefs } from '../lib/plugin-files.mjs';
import { overclaimProblems, preconditionProblems } from '../lib/qa-claims.mjs';
import { cap } from '../lib/budgets.mjs';

const read = (rel) => fs.readFileSync(path.join(PLUGIN_ROOT, rel), 'utf8');
const agentFiles = fs.readdirSync(path.join(PLUGIN_ROOT, 'agents')).filter((n) => n.endsWith('.md'));
const phaseSkills = fs.readdirSync(path.join(PLUGIN_ROOT, 'skills')).filter((n) => n.startsWith('flow-'));

/** Markdown heading texts (without the leading #s). */
function headings(text) {
  return [...text.matchAll(/^#{1,6}\s+(.+?)\s*$/gm)].map((m) => m[1]);
}

/** Patterns (as source strings) that match no heading of `text`. */
function missingHeadings(text, patterns) {
  const hs = headings(text);
  return patterns.filter((p) => !hs.some((h) => p.test(h))).map(String);
}

/** Patterns (as source strings) that do not match anywhere in `text`. */
function missingMentions(text, patterns) {
  return patterns.filter((p) => !p.test(text)).map(String);
}

/** Body of the section whose heading matches `re`, up to the next heading of the same or higher level. */
function section(text, re) {
  const lines = text.split('\n');
  const start = lines.findIndex((l) => /^#{1,6}\s/.test(l) && re.test(l));
  if (start < 0) return '';
  const level = /^#+/.exec(lines[start])[0].length;
  const end = lines.findIndex((l, i) => i > start && new RegExp(`^#{1,${level}}\\s`).test(l));
  return lines.slice(start, end < 0 ? undefined : end).join('\n');
}

// ---- required sections (REQ-003 S2) ----

const REQUIRED_SECTIONS = {
  'skills/using-ai-flow/SKILL.md': [/Identity Inheritance/, /^Instruction Priority$/, /^Flow Commands$/, /Agent Mapping/, /^Dependency Graph$/, /^Coordinator protocol$/],
  'skills/coordinating-commands/SKILL.md': [/Command procedures/, /Artifact Tracking/],
  'skills/coordinating-apply/SKILL.md': [/Coordinating apply/, /Rework Protocol/, /Ecosystem Enhancement/],
  'skills/coordinating-qa/SKILL.md': [/Coordinating qa-verify/, /Routing/, /^QA gate$/, /^QA rework$/],
  'skills/_shared/persistence-contract.md': [/Artifact Store Mode/, /Fallback Mode: `none`/],
  'agents/explorer.md': [/Question Rounds/, /Readiness question/, /Refinement Round/],
  'agents/debugger.md': [/Root Cause Investigation/],
};

for (const [rel, patterns] of Object.entries(REQUIRED_SECTIONS)) {
  test(`required sections: ${rel}`, () => {
    assert.deepEqual(missingHeadings(read(rel), patterns), []);
  });
}

for (const file of agentFiles.filter((f) => f !== 'orchestrator.md')) {
  test(`return contract: agents/${file} has a "Return Contract" heading`, () => {
    assert.deepEqual(missingHeadings(read(`agents/${file}`), [/Return Contract/]), []);
  });
}

test('negative: a missing heading is reported, and a mention in prose does not count as a heading', () => {
  assert.deepEqual(missingHeadings('# Doc\n\nSee the Return Contract below.\n', [/Return Contract/]), ['/Return Contract/']);
  assert.deepEqual(missingHeadings('# Doc\n\n## Return Contract\n', [/Return Contract/]), []);
});

// ---- phase skills name their agent (tightened to ai-flow:<agent> in Task 2.3) ----

/** Problems with a phase map: each flow-* skill must map to an agent that has an agent file. */
export function phaseMapProblems(map, agentExists) {
  return Object.entries(map).filter(([, agent]) => !agentExists(agent)).map(([skill, agent]) => `${skill} -> ${agent} has no agent file`);
}

const agentFileExists = (agent) => fs.existsSync(path.join(PLUGIN_ROOT, 'agents', `${agent}.md`));

test('phase map loads: 11 flow-* skills, each mapped to an existing agent', () => {
  const map = loadPhaseMap();
  assert.equal(Object.keys(map).length, 11);
  assert.equal(map['flow-explore'], 'explorer');
  assert.equal(map['flow-init'], 'initializer');
  assert.equal(map['flow-debug'], 'debugger');
  assert.equal(map['flow-qa-verify'], 'qa-verifier');
  assert.deepEqual(phaseMapProblems(map, agentFileExists), []);
});

test('negative: flow-qa-verify mapped to a missing agent is flagged (REQ-038 S2)', () => {
  const map = { ...loadPhaseMap(), 'flow-qa-verify': 'ghost-agent' };
  assert.deepEqual(phaseMapProblems(map, agentFileExists), ['flow-qa-verify -> ghost-agent has no agent file']);
});

const SKILL_AGENT = loadPhaseMap();
// Thin user-only entry points (B4 D-2): the protocol lives in using-ai-flow; coordinator.test.mjs guards these.
const MIGRATED = new Set(phaseSkills);

test('every flow-* skill has a mapped agent', () => {
  assert.deepEqual(phaseSkills.filter((s) => !SKILL_AGENT[s]), []);
});

// Self-guard and READ_REF tests for phase skills were replaced in B4 Task 2.4: all 10 flow-* skills are thin user-only
// entry points with no TDD guide reference; coordinator.test.mjs guards them ('phase skill is user-only and thin').

// ---- orchestrator launches agents by type, never points them at phase skills (REQ-019 S2/S3, D2b) ----

/** Problems with the orchestrator "Sub-Agent Launch Template" section. */
function launchTemplateViolations(orchestratorText) {
  const t = section(orchestratorText, /Sub-Agent Launch Template/);
  if (!t) return ['no Sub-Agent Launch Template section'];
  const v = [];
  if (/Skill file:/i.test(t)) v.push('template tells the agent which skill file to load');
  if (/Read and follow .*flow-[a-z{}]+\/SKILL\.md/.test(t)) v.push('template tells the agent to read a phase SKILL.md');
  if (!/subagent_type/.test(t) || !t.includes('`ai-flow:{agent}`')) v.push('template does not launch by subagent_type `ai-flow:{agent}`');
  if (!t.includes('${CLAUDE_PLUGIN_ROOT}/skills/_shared/tdd-protocol.md') && !/`_shared\/tdd-protocol\.md` in the ai-flow plugin/.test(t)) v.push('shared protocol is not the tdd-protocol READ_REF or plain-path reference');
  return v;
}

test('orchestrator launch template: agent by subagent_type, no skill file, TDD guide as READ_REF', () => {
  assert.deepEqual(launchTemplateViolations(read('skills/using-ai-flow/SKILL.md')), []);
});

test('negative: a launch template that hands the agent a skill file is flagged', () => {
  const bad = '## Sub-Agent Launch Template\n1. **Skill file:** The corresponding `flow-{phase}` skill\n5. **Shared protocols:** `_shared/tdd-protocol.md`\n## Next\n';
  assert.deepEqual(launchTemplateViolations(bad), [
    'template tells the agent which skill file to load',
    'template does not launch by subagent_type `ai-flow:{agent}`',
    'shared protocol is not the tdd-protocol READ_REF or plain-path reference',
  ]);
});

/** Problems with launch template item 5: the TDD guide goes to debug; the implementer opens it on demand. */
function launchGuideProblems(skillText) {
  const item = section(skillText, /Sub-Agent Launch Template/).split('\n').find((l) => l.startsWith('5. **Shared protocols:**')) ?? '';
  const problems = [];
  if (/for apply/.test(item)) problems.push('launch item 5 hands the TDD guide to apply');
  if (!/implementer opens it on demand/.test(item)) problems.push('launch item 5 does not say the implementer opens the guide on demand');
  return problems;
}

test('launch item 5 names the TDD guide for debug and on demand for the implementer (REQ-005 S1)', () => {
  assert.deepEqual(launchGuideProblems(read('skills/using-ai-flow/SKILL.md')), []);
});

test('negative: a launch template that hands the TDD guide to apply is flagged (REQ-005 S1)', () => {
  const bad = "## Sub-Agent Launch Template\n5. **Shared protocols:** `_shared/tdd-protocol.md` in the ai-flow plugin's skills directory, for apply and debug.\n## Next\n";
  assert.deepEqual(launchGuideProblems(bad), [
    'launch item 5 hands the TDD guide to apply',
    'launch item 5 does not say the implementer opens the guide on demand',
  ]);
});

// ---- ported content contracts ----

test('using-ai-flow keeps the SUBAGENT-STOP guard', () => {
  assert.match(read('skills/using-ai-flow/SKILL.md'), /<SUBAGENT-STOP>[\s\S]+<\/SUBAGENT-STOP>/);
});

// Fallback protocol content: engram-fallback.md since Task 3.3; persistence-contract.md keeps a "Fallback Mode: none" pointer.
const FALLBACK_DOC = 'skills/_shared/engram-fallback.md';
const FALLBACK_MENTIONS = [/inline/i, /install[\s\S]{0,80}engram|engram[\s\S]{0,80}install/i, /mem_search|mem_save|mem_get_observation/, /multi-session|session[\s\S]{0,40}lost|conversation[\s\S]{0,20}ends/i];

test('engram fallback protocol: inline artifacts, skipped mem_* calls, install recommendation, multi-session limitation', () => {
  assert.deepEqual(missingMentions(read(FALLBACK_DOC), FALLBACK_MENTIONS), []);
});

test('negative: missingMentions reports each absent pattern', () => {
  assert.equal(missingMentions('Pass artifacts inline.', FALLBACK_MENTIONS).length, 3);
});

// Every agent points at the one engram-fallback file (REQ-009 S2/S3, REQ-028). Replaces the 9-agent inline-note check.
const FALLBACK_REF = '${CLAUDE_PLUGIN_ROOT}/skills/_shared/engram-fallback.md';
// The deprecated orchestrator stub (R2) is never launched, so it carries no fallback pointer.
for (const file of agentFiles.filter((f) => f !== 'orchestrator.md')) {
  test(`engram fallback pointer: agents/${file} references engram-fallback.md exactly once`, () => {
    assert.equal(read(`agents/${file}`).split('\n').filter((l) => l.includes(FALLBACK_REF)).length, 1);
  });
}

// Signature text of the old per-agent paragraph; it may live only in engram-fallback.md.
const FALLBACK_SIGNATURES = [/skip mem_search\/mem_get_observation/i, /\(session context shows "engram not found"\)/, /skip engram calls/i];

/** Runtime files (other than engram-fallback.md) that still carry fallback-paragraph signature text. */
function fallbackDuplicates(files, readFile) {
  return files.filter((f) => !f.endsWith('_shared/engram-fallback.md') && FALLBACK_SIGNATURES.some((re) => re.test(readFile(f))));
}

test('no duplicated engram-fallback prose outside engram-fallback.md', () => {
  assert.deepEqual(fallbackDuplicates(listRuntimeMd(), read), []);
});

test('negative: an agent copy that still carries the old fallback paragraph is flagged', () => {
  const old = '**Engram fallback:** If engram is unavailable (session context shows "engram not found"), skip mem_search/mem_get_observation calls.';
  assert.deepEqual(fallbackDuplicates(['agents/x.md', 'skills/_shared/engram-fallback.md'], () => old), ['agents/x.md']);
});

test('explorer returns approaches + a readiness question as open_questions', () => {
  assert.deepEqual(missingMentions(read('agents/explorer.md'), [/open_questions/, /needs_input/, /Ready to proceed/, /refined problem statement/, /3 (refinement )?rounds|maximum of 3|max(imum)? 3/i]), []);
});

test('explorer summarizes the iterative discovery loop', () => {
  assert.deepEqual(missingMentions(read('agents/explorer.md'), [/iterative/i, /refinement/i, /readiness/i, /brainstorm/i]), []);
});

test('proposer treats the brainstorm as optional and handles it missing', () => {
  assert.deepEqual(missingMentions(read('agents/proposer.md'), [/brainstorm[\s\S]{0,200}OPTIONAL|OPTIONAL[\s\S]{0,200}brainstorm/, /not found/]), []);
});

/** Mentions the archivist Retro lacks for the advisory skill-creator hint. */
function skillCreationHintProblems(archivistText) {
  return missingMentions(section(archivistText, /Retro/), [/reusable pattern/i, /skill-creator/, /suggest/i]);
}

test('orchestrator suggests (never forces) skill creation for reusable patterns', () => {
  assert.deepEqual(skillCreationHintProblems(read('agents/archivist.md')), []);
});

test('negative: an archivist copy without the skill-creator hint is flagged (REQ-025 S2)', () => {
  const archivist = read('agents/archivist.md');
  const withoutHint = archivist.replace(/[^.{]*skill-creator[^.]*\./g, '');
  assert.notEqual(withoutHint, archivist);
  assert.ok(skillCreationHintProblems(withoutHint).includes('/skill-creator/'));
});

test('orchestrator identity inheritance is a conditional AGENTS.md overlay', () => {
  const s = section(read('skills/using-ai-flow/SKILL.md'), /Identity Inheritance/);
  assert.deepEqual(missingMentions(s, [/AGENTS\.md/, /if.*exists|if one exists|if present/i, /overlay|on top of|in addition|complement/i]), []);
});

test('orchestrator suggests worktrees as optional, with a git worktree add fallback', () => {
  const o = read('skills/coordinating-apply/SKILL.md');
  assert.deepEqual(missingMentions(o, [/superpowers:using-git-worktrees/, /git worktree add/, /worktree[\s\S]{0,400}(optional|suggest|never required|if available|consider)/i]), []);
});

const ECOSYSTEM = {
  implementer: /superpowers:dispatching-parallel-agents/,
  debugger: /superpowers:systematic-debugging/,
  verifier: /superpowers:verification-before-completion/,
  explorer: /superpowers:brainstorming/,
};
for (const [agent, skillRe] of Object.entries(ECOSYSTEM)) {
  test(`ecosystem enhancement: agents/${agent}.md names its superpowers skill and stays self-sufficient without it`, () => {
    const s = section(read(`agents/${agent}.md`), /Ecosystem Enhancement/);
    assert.ok(s, 'has an Ecosystem Enhancement section');
    assert.deepEqual(missingMentions(s, [skillRe, /otherwise|not installed|not available|self-sufficient/i]), []);
  });
}

test('ecosystem enhancement: coordinating-apply (coordinator detail) names its superpowers skill and stays self-sufficient without it', () => {
  const s = section(read('skills/coordinating-apply/SKILL.md'), /Ecosystem Enhancement/);
  assert.ok(s, 'has an Ecosystem Enhancement section');
  assert.deepEqual(missingMentions(s, [/superpowers:dispatching-parallel-agents/, /otherwise|not installed|not available|self-sufficient/i]), []);
});

test('negative: section() scopes a check to one heading', () => {
  const t = '# A\n## Ecosystem Enhancement\nuse superpowers:x\n## Other\nnot installed\n';
  assert.deepEqual(missingMentions(section(t, /Ecosystem Enhancement/), [/not installed/]), ['/not installed/']);
});

test('run-hook.cmd is a cmd/bash polyglot (CMDBLOCK, Git Bash lookup, exec bash)', () => {
  assert.deepEqual(missingMentions(read('hooks/run-hook.cmd'), [/CMDBLOCK/, /Git\\bin\\bash\.exe/, /exec bash/]), []);
});

test('run-hook.cmd session-start output equals running session-start directly', () => {
  const env = { PATH: '/usr/bin:/bin', HOME: fs.mkdtempSync(path.join(os.tmpdir(), 'aiflow-home-')), CLAUDE_PLUGIN_ROOT: PLUGIN_ROOT };
  const direct = spawnSync('bash', [path.join(PLUGIN_ROOT, 'hooks/session-start')], { env, encoding: 'utf8' });
  const viaWrapper = spawnSync('bash', [path.join(PLUGIN_ROOT, 'hooks/run-hook.cmd'), 'session-start'], { env, encoding: 'utf8' });
  assert.equal(direct.status, 0, direct.stderr);
  assert.ok(direct.stdout.length > 0);
  assert.equal(viaWrapper.stdout, direct.stdout);
});

// ---- engram fallback: one shared file (REQ-009 S1, D3) ----

const ENGRAM_FALLBACK = 'skills/_shared/engram-fallback.md';
const exists = (rel) => fs.existsSync(path.join(PLUGIN_ROOT, rel));

/** The engram install URL the SessionStart hook prints. */
function hookEngramUrl() {
  return /https:\/\/github\.com\/[^\s"']*engram/.exec(read('hooks/session-start'))?.[0];
}

/** Content problems of an engram-fallback document. */
function engramFallbackProblems(text, url) {
  const p = missingHeadings(text, [/When it applies/i, /Sub-agents/i, /Coordinator/i, /Limitations/i]).map((h) => `heading ${h}`);
  const applies = section(text, /When it applies/i);
  const sub = section(text, /Sub-agents/i);
  const coord = section(text, /Coordinator/i);
  p.push(...missingMentions(applies, [/engram not found/, /mem_\* tools[^.\n]*(absent|missing|not available)/i, /mem_\*[^.\n]*(errors?|fails?)/i]).map((m) => `detection ${m}`));
  p.push(...missingMentions(sub, [/skip[^.\n]*mem_search/i, /mem_get_observation/, /mem_save/, /inline[^.\n]*launch prompt|launch prompt[^.\n]*inline/i, /artifacts\[\]\.content/, /multi-session continuity/i]).map((m) => `sub-agents ${m}`));
  p.push(...missingMentions(coord, [/inline/i, /every launch/i]).map((m) => `coordinator ${m}`));
  if (!url || !text.includes(url)) p.push(`install URL ${url} missing`);
  return p;
}

test('engram-fallback.md: detection, sub-agent and coordinator actions, limitations, hook install URL', () => {
  assert.ok(exists(ENGRAM_FALLBACK), `${ENGRAM_FALLBACK} exists`);
  assert.deepEqual(engramFallbackProblems(read(ENGRAM_FALLBACK), hookEngramUrl()), []);
});

test('negative: an engram-fallback doc without the orchestrator section or the hook URL is flagged', () => {
  const bad = '# Engram fallback\n## When it applies\n"engram not found"; mem_* tools are absent; a mem_* call errors.\n## Sub-agents\nSkip mem_search, mem_get_observation and mem_save. Use the artifacts passed inline in the launch prompt. Return artifacts[].content. Warn: no multi-session continuity.\n## Limitations\nLost on compaction.\n';
  assert.deepEqual(engramFallbackProblems(bad, 'https://github.com/x/engram'), ['heading /Coordinator/i', 'coordinator /inline/i', 'coordinator /every launch/i', 'install URL https://github.com/x/engram missing']);
});

// ---- state ownership: orchestrator, proposer and archivist write flow/{change}/state (REQ-023, D10) ----

/** Problems with how a doc describes state writers: both extra writers named in its state section, no stale claims. */
function stateWriterProblems(text, sectionRe) {
  const s = section(text, sectionRe);
  const p = [];
  if (!s) return [`no section ${sectionRe}`];
  for (const w of ['(orchestrator|coordinator)', 'proposer', 'archivist']) if (!new RegExp(`\\b${w}\\b`).test(s)) p.push(`state section does not name the ${w}`);
  if (/sub-agents do not save state/i.test(text)) p.push('says sub-agents do not save state');
  if (/maintained only in the orchestrator's conversation/i.test(text)) p.push("says state lives only in the orchestrator's conversation");
  return p;
}

test('orchestrator.md names the orchestrator, proposer and archivist as state writers', () => {
  assert.deepEqual(stateWriterProblems(read('skills/using-ai-flow/SKILL.md'), /DAG State Updates/), []);
});

test('persistence-contract.md names the same state writers and drops the conversation-only claim', () => {
  assert.deepEqual(stateWriterProblems(read('skills/_shared/persistence-contract.md'), /DAG State Persistence/), []);
});

test('Artifact Tracking: the DAG state row lists the proposer and archivist too', () => {
  const row = topicKeyRows(section(read('skills/coordinating-commands/SKILL.md'), /Artifact Tracking/)).find((r) => r.type === 'state');
  assert.match(row.rest, /(orchestrator|coordinator)[^|]*proposer[^|]*archivist/);
});

test('negative: a state section that omits the archivist (and keeps the stale sentence) is flagged', () => {
  const bad = '## DAG State Updates\nThe orchestrator saves state; sub-agents do not save state (except proposer).\n';
  assert.deepEqual(stateWriterProblems(bad, /DAG State Updates/), ['state section does not name the archivist', 'says sub-agents do not save state']);
});

// Two-step recovery is described once, in engram-convention.md (REQ-009 S4).
const NUMBERED_RECOVERY = (t) => /^\s*\d+\..*mem_search\(/m.test(t) && /^\s*\d+\..*mem_get_observation\(/m.test(t);

test('two-step recovery is spelled out in engram-convention.md only; persistence-contract.md points to it', () => {
  assert.ok(NUMBERED_RECOVERY(read('skills/_shared/engram-convention.md')), 'engram-convention has the numbered steps');
  const pc = read('skills/_shared/persistence-contract.md');
  assert.ok(!NUMBERED_RECOVERY(pc), 'persistence-contract restates the steps');
  assert.match(pc, /engram-convention\.md[^\n]*Two-Step Recovery|Two-Step Recovery[^\n]*engram-convention\.md/);
});

test('negative: a doc restating the numbered mem_search / mem_get_observation steps is detected', () => {
  assert.ok(NUMBERED_RECOVERY('1. `mem_search(query: k)` -> id\n2. `mem_get_observation(id)` -> content\n'));
});

// ---- engram size rule: split large artifacts into indexed part keys below the ~50k search truncation ----

const ENGRAM_DOCS = ['skills/_shared/engram-convention.md', 'skills/_shared/persistence-contract.md'];
const SPLIT_RULE_ELEMENTS = [
  [/45,000|45k/, 'no 45k split threshold'],
  [/part-2|part-N|numbered part/i, 'no numbered part keys'],
  [/\bindex\b/i, 'no index of the parts'],
  [/\btail\b/i, 'no tail check after saving'],
  [/per-task|one key per task/i, 'no per-task keys preference'],
];

/** Problems of the engram size rule, read from the paragraphs of `text` that talk about splitting. */
function engramSizeRuleProblems(text, name) {
  const rule = text.split(/\n\s*\n/).filter((p) => /\bsplit/i.test(p)).join('\n\n');
  const problems = SPLIT_RULE_ELEMENTS.filter(([re]) => !re.test(rule)).map(([, problem]) => `${name}: ${problem}`);
  if (/\b50(,000|k)\b/i.test(rule)) problems.push(`${name}: 50k split threshold`);
  return problems;
}

test('engram-convention.md and persistence-contract.md state the 45k split rule (REQ-026 S1)', () => {
  assert.deepEqual(ENGRAM_DOCS.flatMap((rel) => engramSizeRuleProblems(read(rel), path.basename(rel))), []);
});

test('negative: a persistence-contract copy without the split rule is flagged (REQ-026 S2)', () => {
  const pc = read('skills/_shared/persistence-contract.md');
  const withoutRule = pc.split(/\n\s*\n/).filter((p) => !/\bsplit/i.test(p)).join('\n\n');
  assert.deepEqual(engramSizeRuleProblems(withoutRule, 'persistence-contract.md'), SPLIT_RULE_ELEMENTS.map(([, problem]) => `persistence-contract.md: ${problem}`));
});

test('negative: a copy stating a 50k split threshold is flagged (REQ-026 S3)', () => {
  const pc = read('skills/_shared/persistence-contract.md').replaceAll(/45,000|45k/g, '50,000');
  assert.deepEqual(engramSizeRuleProblems(pc, 'persistence-contract.md'), ['persistence-contract.md: no 45k split threshold', 'persistence-contract.md: 50k split threshold']);
});

// ---- topic-key consistency (replaces the per-file brainstorm greps) ----

/** Rows `| Artifact | `flow/{change-name}/<type>` | ... |` of a markdown table, as {artifact, type, rest}. */
function topicKeyRows(text) {
  return [...text.matchAll(/^\|\s*([^|]+?)\s*\|\s*`flow\/\{change-name\}\/([a-z-]+)`\s*\|(.*)$/gm)].map((m) => ({ artifact: m[1], type: m[2], rest: m[3] }));
}

/** Problems: tracked types missing from the convention table, or producers that never mention their key. */
function topicKeyProblems(orchestratorText, conventionText, readAgent) {
  const conv = new Set(topicKeyRows(conventionText).map((r) => r.type));
  const problems = [];
  for (const row of topicKeyRows(section(orchestratorText, /Artifact Tracking/))) {
    if (!conv.has(row.type)) problems.push(`${row.type}: not in engram-convention`);
    // The producer cell names one agent, optionally followed by "(also <agent>, <agent>)".
    for (const producer of row.rest.split('|')[0].match(/[a-z][a-z-]*/g).filter((w) => w !== 'also' && w !== 'coordinator')) {
      const text = readAgent(producer);
      if (text === null) problems.push(`${row.type}: producer '${producer}' has no agent file`);
      else if (!text.includes(`flow/{change-name}/${row.type}`)) problems.push(`${row.type}: agents/${producer}.md never mentions its key`);
    }
  }
  return problems;
}

const readAgentOrNull = (name) => (fs.existsSync(path.join(PLUGIN_ROOT, 'agents', `${name}.md`)) ? read(`agents/${name}.md`) : null);

test('topic keys: every tracked artifact is in the engram convention and its producer mentions its key', () => {
  const tracked = topicKeyRows(section(read('skills/coordinating-commands/SKILL.md'), /Artifact Tracking/));
  assert.ok(tracked.length >= 10, `orchestrator tracks ${tracked.length} artifacts`);
  assert.deepEqual(topicKeyProblems(read('skills/coordinating-commands/SKILL.md'), read('skills/_shared/engram-convention.md'), readAgentOrNull), []);
});

test('negative: topic-key check flags a type missing from the convention and a silent producer', () => {
  const orch = '## Artifact Tracking\n| A | Key | Producer |\n| Spec | `flow/{change-name}/spec` | specifier | Yes |\n| Notes | `flow/{change-name}/notes` | specifier | No |\n';
  const conv = '| Spec | `flow/{change-name}/spec` | x |\n';
  const problems = topicKeyProblems(orch, conv, () => 'writes flow/{change-name}/spec');
  assert.deepEqual(problems, ['notes: not in engram-convention', 'notes: agents/specifier.md never mentions its key']);
});

test('a hyphenated producer qa-verifier resolves to agents/qa-verifier.md', () => {
  const orch = '## Artifact Tracking\n| QA verify report | `flow/{change-name}/qa-verify-report` | qa-verifier | No |\n';
  const conv = '| QA verify report | `flow/{change-name}/qa-verify-report` | x |\n';
  const readAgent = (name) => (name === 'qa-verifier' ? 'saves flow/{change-name}/qa-verify-report' : null);
  assert.deepEqual(topicKeyProblems(orch, conv, readAgent), []);
});

/** Problems with the qa-verify-report row of an Artifact Tracking section. */
function qaArtifactRowProblems(text) {
  const row = topicKeyRows(section(text, /Artifact Tracking/)).find((r) => r.type === 'qa-verify-report');
  if (!row) return ['no qa-verify-report row'];
  return row.rest.split('|')[0].trim() === 'qa-verifier' ? [] : ['qa-verify-report producer is not qa-verifier'];
}

test('coordinating-commands tracks the qa-verify-report artifact, produced by qa-verifier (REQ-030 S1)', () => {
  assert.deepEqual(qaArtifactRowProblems(read('skills/coordinating-commands/SKILL.md')), []);
});

test('negative: coordinating-commands without the qa-verify-report Artifact Tracking row is flagged (REQ-030 S3)', () => {
  const bad = read('skills/coordinating-commands/SKILL.md').replace(/^\|[^\n]*flow\/\{change-name\}\/qa-verify-report[^\n]*\n/m, '');
  assert.deepEqual(qaArtifactRowProblems(bad), ['no qa-verify-report row']);
  const wrongProducer = '## Artifact Tracking\n| QA verify report | `flow/{change-name}/qa-verify-report` | verifier | No |\n';
  assert.deepEqual(qaArtifactRowProblems(wrongProducer), ['qa-verify-report producer is not qa-verifier']);
});

test('engram-convention rows give an example per topic key', () => {
  for (const row of topicKeyRows(read('skills/_shared/engram-convention.md'))) {
    assert.match(row.rest, new RegExp(`\`flow/[a-z-]+/${row.type}\``), `${row.type} example`);
  }
});

// ---- legacy retirement (REQ-026 S1, S3) ----

// test_batch3_skill_sync.sh goes with skill-sync (Task 1.4, references.test.mjs).
test('legacy grep-only batch scripts are retired', () => {
  const left = ['test_batch1.sh', 'test_batch2.sh', 'test_batch4.sh'].filter((n) => fs.existsSync(path.join(PLUGIN_ROOT, 'tests', n)));
  assert.deepEqual(left, []);
});

// Coercion phrases must not be asserted by tests (REQ-026 S3). The list itself is the only allowed occurrence.
const COERCION_PHRASES = ['Iron Law', 'No exceptions', 'Delete means delete', 'NEVER SKIP', 'non-negotiable', 'protocol violation'];

/**
 * Test-source lines whose string or regex literals contain a coercion phrase. Comments are skipped, and so are
 * the lines defining COERCION_PHRASES and COERCION_FIXTURE (the banned list and its negative-test data).
 */
function coercionAssertions(file, text) {
  return text.split('\n').flatMap((l, i) => {
    if (/^\s*(\/\/|#)/.test(l) || /COERCION_(PHRASES|FIXTURE) = /.test(l)) return [];
    const literals = [...l.matchAll(/(['"`])((?:\\.|(?!\1).)*)\1|\/((?:\\.|[^/\n])+)\/[gimsuy]*/g)].map((m) => m[2] ?? m[3] ?? '');
    return literals.some((s) => COERCION_PHRASES.some((p) => s.toLowerCase().includes(p.toLowerCase()))) ? [`${file}:${i + 1}`] : [];
  });
}

test('no test source asserts coercion phrases', () => {
  const files = [];
  const walk = (dir) => {
    for (const n of fs.readdirSync(dir)) {
      const abs = path.join(dir, n);
      if (fs.statSync(abs).isDirectory()) { if (n !== 'fixtures') walk(abs); } else if (/\.(mjs|sh)$/.test(n)) files.push(abs);
    }
  };
  walk(path.join(PLUGIN_ROOT, 'tests'));
  const hits = files.flatMap((f) => coercionAssertions(path.relative(PLUGIN_ROOT, f), fs.readFileSync(f, 'utf8')));
  assert.deepEqual(hits, []);
});

test('negative: a test that greps for a coercion phrase is flagged', () => {
  const COERCION_FIXTURE = 'if grep -q "Iron Law" verifier.md; then pass; fi\nassert.match(t, /no exceptions/i);\n# Iron Law in a comment\n';
  assert.deepEqual(coercionAssertions('x.sh', COERCION_FIXTURE), ['x.sh:1', 'x.sh:2']);
});

// ---- TDD guide: one de-coerced, budgeted guide (REQ-014, D4) ----

const TDD_GUIDE = 'skills/_shared/tdd-protocol.md';
const TDD_LIMITS = { words: cap('tdd-guide-words'), chars: cap('tdd-guide-chars') };

// Numbered sections "## N. Title" so that agents can point at "§N" (D4 outline §0-§13).
const TDD_SECTIONS = [
  [0, /purpose|how to (read|use)/i],
  [1, /why test.first/i],
  [2, /loop|red.*green.*refactor/i],
  [3, /test list|next test/i],
  [4, /granularity|step size/i],
  [5, /test doubles|fakes.*mocks/i],
  [6, /outside-in.*inside-out|inside-out.*outside-in/i],
  [7, /acceptance|tracer/i],
  [8, /refactor(ing)? discipline/i],
  [9, /legacy|characteri[sz]ation/i],
  [10, /when tdd does not apply/i],
  [11, /failure modes/i],
  [12, /in ai-flow/i],
  [13, /test discovery/i],
];

/** Body of guide section §n (the "## n. ..." heading up to the next h2), or '' when absent. */
const tddSection = (text, n) => section(text, new RegExp(`^##\\s+${n}\\.\\s`));

/** Banned coercion phrases found in `text` (case-insensitive). */
function coercionHits(text) {
  return COERCION_PHRASES.filter((p) => text.toLowerCase().includes(p.toLowerCase()));
}

/** Budget overruns of `text` against TDD_LIMITS. */
function budgetProblems(text) {
  const words = text.split(/\s+/).filter(Boolean).length;
  const p = [];
  if (words > TDD_LIMITS.words) p.push(`words ${words} > ${TDD_LIMITS.words}`);
  if (text.length > TDD_LIMITS.chars) p.push(`chars ${text.length} > ${TDD_LIMITS.chars}`);
  return p;
}

const guide = () => read(TDD_GUIDE);

for (const [n, topic] of TDD_SECTIONS) {
  test(`TDD guide §${n} heading: ${topic}`, () => {
    const heading = headings(guide()).find((h) => new RegExp(`^${n}\\.\\s`).test(h));
    assert.ok(heading, `no "## ${n}. ..." heading`);
    assert.match(heading, topic);
  });
}

test('TDD guide carries no coercion phrases (REQ-014 S2)', () => {
  assert.deepEqual(coercionHits(guide()), []);
});

test(`TDD guide stays within ${TDD_LIMITS.words} words / ${TDD_LIMITS.chars} chars (REQ-014 S7, D4)`, () => {
  assert.deepEqual(budgetProblems(guide()), []);
});

test('TDD guide directs test-before-code and watching it fail for the expected reason (REQ-014 S4)', () => {
  assert.deepEqual(missingMentions(guide(), [
    /write the test (first|before)[^.\n]*(code|implementation)|test before (the )?(code|implementation)/i,
    /fail[^.\n]*for the (expected|right) reason/i,
  ]), []);
});

test('TDD guide §1 gives the reason behind each core practice (REQ-014 S2)', () => {
  assert.deepEqual(missingMentions(tddSection(guide(), 1), [/never (saw|seen)[^.\n]*fail/i, /caller/i, /small steps/i, /regression/i]), []);
});

test('TDD guide §2: RED, GREEN and REFACTOR each say why (REQ-014 S2)', () => {
  const loop = tddSection(guide(), 2);
  for (const step of ['RED', 'GREEN', 'REFACTOR']) {
    assert.match(section(loop, new RegExp(`^###\\s+${step}\\b`)), /\bwhy\b|because|so that/i, `${step} has no rationale`);
  }
});

for (const n of [3, 4, 5, 6, 9, 11]) {
  test(`TDD guide §${n} is concrete: it has an example or decision heuristic (REQ-014 S5)`, () => {
    assert.match(tddSection(guide(), n), /e\.g\.|\bexample\b|```/i);
  });
}

test('negative: a guide with a coercion phrase or over budget is flagged; a section without an example is not concrete', () => {
  const COERCION_FIXTURE = `# Guide\n\n## 2. The loop\n\n${COERCION_PHRASES[0]}: write tests.\n`;
  assert.deepEqual(coercionHits(COERCION_FIXTURE), [COERCION_PHRASES[0]]);
  assert.deepEqual(budgetProblems('word '.repeat(2700)), ['words 2700 > 2600']);
  assert.doesNotMatch(tddSection('## 3. Next test\nPick a good one.\n## 4. Granularity\nE.g. tiny.\n', 3), /e\.g\.|\bexample\b|```/i);
});

/** Problems with the exceptions section (§10): exempt kinds, their replacement verification, the config caveat, the record format. */
function exceptionsProblems(s10) {
  const p = [];
  const KINDS = { 'docs-only': /docs?(-only)?\b/i, 'config-only': /config(-only)?\b/i, 'prompt-only': /prompt(-only)?\b|agent\/skill markdown/i };
  const rows = s10.split('\n').filter((l) => l.startsWith('|'));
  for (const [kind, re] of Object.entries(KINDS)) {
    const row = rows.find((r) => re.test(r.split('|')[1] ?? ''));
    if (!row) p.push(`no row for ${kind}`);
    else if (!/validat|lint|structural|schema|smoke|eval|suite|check/i.test(row.split('|')[2] ?? '')) p.push(`${kind}: no replacement verification`);
  }
  if (!/behaviou?r[^.\n]*not exempt|not exempt[^.\n]*behaviou?r/i.test(s10)) p.push('behaviour-changing config is not called out as not exempt');
  if (!s10.includes('TDD n/a: <reason>; verified by <command>')) p.push('no "TDD n/a: <reason>; verified by <command>" record format');
  return p;
}

test('TDD guide §10: exempt kinds with replacement verification, behaviour-changing config not exempt (REQ-014 S3)', () => {
  assert.deepEqual(exceptionsProblems(tddSection(guide(), 10)), []);
});

test('TDD guide §11: failure-modes table with >= 10 rows incl. the key symptoms and the set-aside rationale', () => {
  const s11 = tddSection(guide(), 11);
  const rows = s11.split('\n').filter((l) => l.startsWith('|') && !/^\|\s*-/.test(l)).slice(1);
  assert.ok(rows.length >= 10, `${rows.length} rows`);
  assert.deepEqual(missingMentions(s11, [/passes immediately/i, /fails for the wrong reason/i, /code written before its test[^\n]*set[^\n]*aside/i, /stuck after 3 attempts/i]), []);
});

/** The bold-led paragraph of `role` in guide §12, up to the next bold-led paragraph. */
const roleParagraph = (s12, role) => new RegExp(`\\*\\*${role}[\\s\\S]*?(?=\\n\\*\\*|$)`).exec(s12)?.[0] ?? '';

test('TDD guide §12: implementer, debugger, planner (per-task fields) and verifier', () => {
  const s12 = tddSection(guide(), 12);
  assert.deepEqual(missingMentions(s12, [/\*\*Implementer/, /\*\*Debugger/, /\*\*Planner/, /\*\*Verifier/]), []);
  assert.deepEqual(missingMentions(roleParagraph(s12, 'Planner'), [/spec reference/i, /test file/i, /test command/i, /expected RED/i, /GREEN hint/i, /refactor note/i, /TDD n\/a/, /test plan/i, /regression watch/i]), []);
  assert.deepEqual(missingMentions(roleParagraph(s12, 'Implementer'), [/regression watch/i]), []);
  assert.deepEqual(missingMentions(roleParagraph(s12, 'Verifier'), [/keep test|test plan|regression watch/i]), []);
});

/** Places where the guide still runs a wide suite at GREEN or lets an expected value change outside an update(REQ-x) test. */
function guideWatchProblems(text) {
  const green = section(tddSection(text, 2), /^###\s+GREEN\b/);
  const s11 = tddSection(text, 11);
  const p = [];
  if (!/regression watch/i.test(green)) p.push('§2 GREEN does not name the regression watch');
  if (!/update\(REQ-x\)/.test(s11)) p.push('§11 does not name update(REQ-x)');
  if (/only with a spec reason/i.test(s11)) p.push('§11 still says "only with a spec reason"');
  return p;
}

test('TDD guide §2 GREEN and §11 name the regression watch and update(REQ-x) (REQ-019 S1)', () => {
  assert.deepEqual(guideWatchProblems(guide()), []);
});

test('negative: a guide still saying "only with a spec reason" is flagged (REQ-019 S3)', () => {
  const old = [
    '## 2. The loop', '### GREEN: the smallest change that passes', 'Then run the whole relevant suite, not only the new test.',
    '## 11. Failure modes', '| Symptom | Why it hurts | What to do |', '|---|---|---|',
    '| Weakening an assertion or editing the expected value to get green | Hides a real defect | Only with a spec reason; otherwise report the conflict |',
  ].join('\n');
  assert.deepEqual(guideWatchProblems(old), ['§2 GREEN does not name the regression watch', '§11 does not name update(REQ-x)', '§11 still says "only with a spec reason"']);
});

test('TDD guide §13: plan -> .ai-flow.json testRunner -> stack detection, run once before the first RED (REQ-014 S6)', () => {
  const s13 = tddSection(guide(), 13);
  const at = (re) => s13.search(re);
  const order = [at(/plan/i), at(/`testRunner`/), at(/detect/i)];
  assert.ok(order.every((i) => i >= 0) && order[0] < order[1] && order[1] < order[2], `order ${order}`);
  assert.match(s13, /\.ai-flow\.json/);
  assert.match(s13, /run it once before the first RED/i);
});

test('negative: an exceptions section without config caveat, record format or a prompt row is flagged', () => {
  const bad = '## 10. When TDD does not apply\n| Change | Instead |\n|---|---|\n| Docs-only | link check |\n| Config-only | |\n';
  assert.deepEqual(exceptionsProblems(bad), ['config-only: no replacement verification', 'no row for prompt-only', 'behaviour-changing config is not called out as not exempt', 'no "TDD n/a: <reason>; verified by <command>" record format']);
});

// ---- the TDD guide is the single TDD source (REQ-015, REQ-029, decision 1: strict, no allowlist) ----

const TDD_REF = '${CLAUDE_PLUGIN_ROOT}/skills/_shared/tdd-protocol.md';
const RGR_STEP_BLOCKS = [/RED\s*[—-]\s*Write Failing Test/i, /^#+.*Verify RED/m, /GREEN\s*[—-]\s*Write Minimal Code/i, /^#+.*Verify GREEN/m, /^#+.*\bREFACTOR\b/m];
const TDD_CRAFT_MARKERS = [/ZOMBIES/, /characteri[sz]ation/i, /triangulat/i];
const LAW_HEADING = new RegExp(`^#+\\s*${COERCION_PHRASES[0]}s?\\b`, 'im');

/** Runtime md files (other than the guide) that define RGR step blocks or carry the guide's craft vocabulary. */
function tddDuplicates(files, readFile) {
  return files.filter((f) => !f.endsWith(TDD_GUIDE)).flatMap((f) => {
    const t = readFile(f);
    return [...RGR_STEP_BLOCKS, ...TDD_CRAFT_MARKERS].filter((re) => re.test(t)).map((re) => `${f}: ${re}`);
  });
}

test('no runtime md outside the TDD guide defines RGR step blocks or repeats its craft content', () => {
  assert.deepEqual(tddDuplicates(listRuntimeMd(), read), []);
});

test('negative: an implementer copy with a headed RED step block is flagged', () => {
  const clean = `# Implementer\nFollow the TDD guide at \`${TDD_REF}\`.\n`;
  const copy = `${clean}\n### Step 1: RED — Write Failing Test\n- write one test\n`;
  assert.deepEqual(tddDuplicates(['agents/implementer.md'], () => clean), []);
  assert.deepEqual(tddDuplicates(['agents/implementer.md'], () => copy), ['agents/implementer.md: /RED\\s*[—-]\\s*Write Failing Test/i']);
});

test('implementer.md has no law heading (its TDD rules live in the guide)', () => {
  assert.doesNotMatch(read('agents/implementer.md'), LAW_HEADING);
});

test('no runtime md or README tells agents to follow superpowers:test-driven-development (REQ-015 S2, REQ-029)', () => {
  const files = [...listRuntimeMd().map((f) => [f, read(f)]), ['README.md', fs.readFileSync(path.join(PLUGIN_ROOT, '../../README.md'), 'utf8')]];
  assert.deepEqual(files.filter(([, t]) => t.includes('superpowers:test-driven-development')).map(([f]) => f), []);
});

// Characterized at 45a3873 (before Task 4.3), minus the TDD complement; these must stay unchanged (REQ-015 S2).
const NON_TDD_SUPERPOWERS = {
  'agents/debugger.md': ['superpowers:systematic-debugging'],
  'agents/explorer.md': ['superpowers:brainstorming'],
  'agents/implementer.md': ['superpowers:dispatching-parallel-agents'],
  'agents/verifier.md': ['superpowers:verification-before-completion'],
  'skills/coordinating-apply/SKILL.md': ['superpowers:dispatching-parallel-agents', 'superpowers:finishing-a-development-branch', 'superpowers:using-git-worktrees'],
};

test('non-TDD superpowers references are unchanged', () => {
  const found = {};
  for (const f of listRuntimeMd()) {
    const refs = [...new Set(read(f).match(/superpowers:[a-z-]+/g) ?? [])].sort();
    if (refs.length) found[f] = refs;
  }
  assert.deepEqual(found, NON_TDD_SUPERPOWERS);
});

for (const f of ['agents/implementer.md', 'agents/debugger.md', 'agents/planner.md', 'skills/flow-apply/SKILL.md', 'skills/flow-debug/SKILL.md'].filter((f) => !MIGRATED.has(f.split('/')[1]))) {
  test(`${f} points at the TDD guide READ_REF`, () => {
    assert.ok(read(f).includes(TDD_REF));
  });
}

test('flow-apply and flow-debug carry no TDD step list', () => {
  for (const f of ['skills/flow-apply/SKILL.md', 'skills/flow-debug/SKILL.md']) {
    assert.doesNotMatch(read(f), /verify RED|RED\s*(→|->)\s*\S+/i, f);
  }
});

test('implementer keeps its role mechanics: task scope, tracer sub-steps, commit format, self-review, progress tracking', () => {
  const impl = read('agents/implementer.md');
  assert.deepEqual(missingHeadings(impl, [/^Scope$/, /Self-Review/i, /Progress Tracking/]), []);
  assert.deepEqual(missingMentions(impl, [/tracer sub-step/i, /\(REQ-\{id\}, Scenario \{n\}\)/]), []);
});

// ---- planner TDD rule agrees with guide §10/§12 (TDD n/a for docs/config/prompt-only/mechanical tasks) ----

/** Problems with how a planner text states its TDD rule, relative to guide §10 and §12. */
function plannerTddRuleProblems(text) {
  const problems = [];
  const absolute = text.split('\n').filter((l) => /TDD steps/i.test(l) && l.toLowerCase().includes(COERCION_PHRASES[1].toLowerCase()));
  if (absolute.length) problems.push('TDD steps rule is absolute (contradicts guide §10)');
  if (!/§10/.test(text)) problems.push('no reference to guide §10');
  if (!/TDD n\/a: <reason>; verified by <command>/.test(text)) problems.push('no "TDD n/a: <reason>; verified by <command>" marker');
  if (!/behaviou?r-changing/i.test(text)) problems.push('does not say behaviour-changing tasks get TDD steps');
  return problems;
}

test('planner bakes TDD steps into behaviour-changing tasks and marks the rest TDD n/a per guide §10', () => {
  assert.deepEqual(plannerTddRuleProblems(read('agents/planner.md')), []);
});

test('negative: a planner with the old absolute TDD-steps rule is flagged', () => {
  const old = `## Rules\n\n- Every task MUST have TDD steps — ${COERCION_PHRASES[1].toLowerCase()}\n`;
  assert.deepEqual(plannerTddRuleProblems(old), [
    'TDD steps rule is absolute (contradicts guide §10)',
    'no reference to guide §10',
    'no "TDD n/a: <reason>; verified by <command>" marker',
    'does not say behaviour-changing tasks get TDD steps',
  ]);
});

// ---- TDD guide sentence swaps: run before scaffold, no src mutation, separate tool calls (REQ-011 S2, D-8) ----

/** Problems with the guide's run-before-scaffold, mutation-proof and tool-call-split wording. */
function tddSwapProblems(text) {
  const p = [];
  if (!/run (it|the (new )?test)[^.\n]*before[^.\n]*(creat|scaffold|writ)[^.\n]*(production file|stub|export)/i.test(tddSection(text, 2))) {
    p.push('§2 does not say to run the new test before creating a production file, stub or export');
  }
  if (/temporarily/i.test(text) || /break (the|your) (code|implementation)/i.test(text)) p.push('guide still tells you to break the code temporarily');
  if (!/invert the (expectation|assertion)[^.\n]*stash the implementation/i.test(text)) p.push('mutation proof is not "invert the expectation or stash the implementation"');
  if (!/separate (tool|shell|bash) calls?/i.test(text)) p.push('no rule to write test files and run them in separate tool calls');
  return p;
}

test('TDD guide §2 runs the new test before scaffolding a production file, stub or export (REQ-011 S2, D-8)', () => {
  assert.deepEqual(tddSwapProblems(guide()).filter((x) => x.startsWith('§2')), []);
});

test('TDD guide has no "temporarily break" wording; the mutation proof inverts the expectation or stashes the implementation (REQ-011 S2, D-8)', () => {
  assert.deepEqual(tddSwapProblems(guide()).filter((x) => /break|mutation/.test(x)), []);
});

test('TDD guide puts test writes and test runs in separate tool calls (REQ-011 S2, D-8)', () => {
  assert.deepEqual(tddSwapProblems(guide()).filter((x) => /separate/.test(x)), []);
});

test('negative: the pre-swap guide wording is flagged by the sentence-swap check (REQ-011 S2)', () => {
  const old = '## 2. The loop\n\nAdd the minimal scaffold (an empty function) first. To prove a test can fail, break the code temporarily and watch it go red.\n';
  assert.equal(tddSwapProblems(old).length, 4);
});

// ---- regression watch: one shared doc for dispositions (REQ-001..003) ----

const WATCH_DOC = 'skills/_shared/regression-watch.md';
const WATCH_DOC_WORD_LIMIT = cap('watch-doc-words');
const DISPOSITION_FORMS = [['keep', /\bkeep\b/], ['update(REQ-x)', /update\(REQ-x\)/], ['remove(REQ-x)', /remove\(REQ-x\)/], ['create(REQ-x)', /create\(REQ-x\)/]];
const WATCH_HEADINGS = ['0. Who reads what', '1. Dispositions', '2. Test inventory', '3. Tiered selection', '4. Running the watch', '5. Checking the test diff'];
const WATCH_TIERS = [['tier 1 (related tests)', /tier 1\b/i, /related[- ]tests/i], ['tier 2 (import graph)', /tier 2\b/i, /import graph/i], ['tier 3 (package or module)', /tier 3\b/i, /package|module/i], ['tier 4 (full suite)', /tier 4\b/i, /full suite/i]];
const ESCALATION_TRIGGERS = [['config', /config/i], ['lockfile', /lockfile/i], ['fixtures', /fixtures/i], ['conftest', /conftest/i], ['snapshot', /snapshot/i], ['migration', /migration/i], ['generated code', /generated code/i], ['reflection or DI', /reflection|\bDI\b/], ['wide utilities', /wide utilit/i]];
const PER_STACK_NOTES = [['jest --listTests --findRelatedTests', /--listTests --findRelatedTests/], ['vitest related --run', /vitest related --run/], ['go list -deps -test', /go list -deps -test/], ['pytest-picked is not related-test selection', /pytest-picked[^.\n]*not/i], ['testmon cold start', /testmon[^.\n]*cold/i]];

/** Tiers of §3 that are missing, out of order, or do not name what they select. */
function tierProblems(tiered) {
  const starts = WATCH_TIERS.map(([, at]) => tiered.search(at));
  return WATCH_TIERS.filter(([, , names], i) => {
    const end = starts.slice(i + 1).find((s) => s > starts[i]) ?? tiered.length;
    return starts[i] < 0 || (i > 0 && starts[i] < starts[i - 1]) || !names.test(tiered.slice(starts[i], end));
  }).map(([name]) => `tiers missing or out of order: ${name}`);
}

/** Missing elements of the regression-watch doc, and its word count when over the ceiling. */
function regressionWatchProblems(text) {
  const p = [];
  for (const h of WATCH_HEADINGS) {
    if (!new RegExp(`^##\\s+${h.replace('.', '\\.')}`, 'm').test(text)) p.push(`no "## ${h}" heading`);
  }
  const dispositions = section(text, /^##\s+1\.\s+Dispositions/);
  for (const [form, re] of DISPOSITION_FORMS) {
    if (!re.test(dispositions)) p.push(`no disposition ${form} in §1`);
  }
  if (!/not listed[^.\n]*keep/i.test(text)) p.push('no "a test not listed is keep" rule');
  if (!/path > test name/.test(text)) p.push('no test identity "path > test name"');
  const tiered = section(text, /^##\s+3\.\s+Tiered selection/);
  p.push(...tierProblems(tiered));
  if (!/grep[^.\n]*seed|seed[^.\n]*grep/i.test(tiered)) p.push('grep is not limited to a seed');
  for (const [name, re] of ESCALATION_TRIGGERS) {
    if (!re.test(tiered)) p.push(`escalation trigger missing: ${name}`);
  }
  if (!/empty selection[^.\n]*unknown/i.test(text)) p.push('no empty-selection rule');
  for (const [name, re] of PER_STACK_NOTES) {
    if (!re.test(text)) p.push(`per-stack note missing: ${name}`);
  }
  const words = text.split(/\s+/).filter(Boolean).length;
  if (words > WATCH_DOC_WORD_LIMIT) p.push(`words ${words} > ${WATCH_DOC_WORD_LIMIT}`);
  return p;
}

const watchDoc = () => (fs.existsSync(path.join(PLUGIN_ROOT, WATCH_DOC)) ? read(WATCH_DOC) : '');

test('regression-watch.md content and word ceiling (REQ-001 S1, S3)', () => {
  assert.deepEqual(regressionWatchProblems(watchDoc()), []);
});

test('negative: a regression-watch doc missing an element or over the word ceiling is flagged (REQ-001 S2, S3)', () => {
  const complete = [
    '# Regression watch', '', '## 0. Who reads what', '', '## 1. Dispositions', '',
    '- keep', '- update(REQ-x)', '- remove(REQ-x)', '- create(REQ-x)', '',
    'A test not listed is keep. Test identity: `path > test name`.', '',
    '## 2. Test inventory', '', '## 3. Tiered selection', '',
    '- tier 1: the runner\'s related tests', '- tier 2: the import graph; grep is only its seed', '- tier 3: the package', '- tier 4: the full suite', '',
    'Escalate on config, lockfile, fixtures, conftest, snapshots, migrations, generated code, reflection or DI, very wide utilities.',
    'An empty selection is unknown, not safe.', '',
    'Notes: jest --listTests --findRelatedTests; vitest related --run; go list -deps -test; pytest-picked is not related tests; testmon needs a cold run.', '',
    '## 4. Running the watch', '', '## 5. Checking the test diff', '',
  ].join('\n');
  assert.deepEqual(regressionWatchProblems(complete), []);
  assert.deepEqual(regressionWatchProblems(complete.replace('- update(REQ-x)\n', '')), ['no disposition update(REQ-x) in §1']);
  assert.deepEqual(regressionWatchProblems(complete.replace('- tier 2: the import graph; grep is only its seed\n', '- grep is only a seed\n')), ['tiers missing or out of order: tier 2 (import graph)']);
  assert.deepEqual(regressionWatchProblems(complete.replace('An empty selection is unknown, not safe.\n', '')), ['no empty-selection rule']);
  assert.deepEqual(regressionWatchProblems(complete.replace(' conftest,', '')), ['escalation trigger missing: conftest']);
  const padded = `${complete}${'word '.repeat(700)}`;
  const words = padded.split(/\s+/).filter(Boolean).length;
  assert.deepEqual(regressionWatchProblems(padded), [`words ${words} > ${WATCH_DOC_WORD_LIMIT}`]);
});

const WATCH_REF = '${CLAUDE_PLUGIN_ROOT}/skills/_shared/regression-watch.md';
const WATCH_READERS = ['agents/explorer.md', 'agents/specifier.md','agents/planner.md', 'agents/implementer.md', 'agents/verifier.md'];

/** Files whose text does not point at regression-watch.md. */
function missingWatchRef(files, readFile) {
  return files.filter((f) => !readFile(f).includes(WATCH_REF));
}

test('agents that use the dispositions carry the regression-watch.md READ_REF (REQ-002 S1)', () => {
  assert.deepEqual(missingWatchRef(WATCH_READERS, read), []);
});

test('negative: a verifier copy without the regression-watch.md READ_REF is flagged (REQ-002 S3)', () => {
  assert.deepEqual(missingWatchRef(['agents/verifier.md'], () => '# Verifier\n'), ['agents/verifier.md']);
});

// "empty selection" and --findRelatedTests are not markers: planner and implementer must say the first, initializer.md carries the second.
const WATCH_TIER_SEQUENCE = /tier 1\b[\s\S]{0,400}tier 2\b[\s\S]{0,400}tier 3\b[\s\S]{0,400}tier 4\b/i;
const WATCH_MARKERS = [/conftest/i, /lockfile/i, /go list -deps/, /pytest-picked/, /testmon/i, /--listTests/, WATCH_TIER_SEQUENCE];

/** Runtime md files (other than regression-watch.md) that repeat its tier list or escalation triggers. */
function watchDuplicates(files, readFile) {
  return files.filter((f) => f !== WATCH_DOC).flatMap((f) => {
    const t = readFile(f);
    return WATCH_MARKERS.filter((re) => re.test(t)).map((re) => `${f}: ${re}`);
  });
}

test('tier definitions and escalation triggers live only in regression-watch.md (REQ-002 S1)', () => {
  assert.deepEqual(watchDuplicates(listRuntimeMd(), read), []);
});

test('negative: a planner copy that inlines the four tiers or the escalation triggers is flagged (REQ-002 S2)', () => {
  const pointer = `# Planner\nPick the watch tier per \`${WATCH_REF}\` §3.\n`;
  const inlined = `${pointer}Use tier 1 related tests, tier 2 import graph, tier 3 package, tier 4 full suite; escalate on conftest.\n`;
  assert.deepEqual(watchDuplicates(['agents/planner.md'], () => pointer), []);
  assert.deepEqual(watchDuplicates(['agents/planner.md'], () => inlined), ['agents/planner.md: /conftest/i', `agents/planner.md: ${WATCH_TIER_SEQUENCE}`]);
});

// ---- qa-verify: one shared doc for the map schema, deploy contract, preflight, redaction and verdicts ----

const QA_DOC = 'skills/_shared/qa-verification.md';
const QA_HEADINGS = ['0. Who reads what', '1. Enabling', '2. Verification map schema v1', '4. Deploy confirmation', '5. Preflight', '7. Redaction', '8. Verdicts'];
const QA_SCHEMA_KEYS = ['version', 'environment', 'name', 'baseUrls', 'allowedHosts', 'credentials.env', 'denyPatterns', 'deploy', 'provider', 'branch', 'workflows', 'pathFilter', 'statusCommand', 'timeoutMinutes', 'versionProbe', 'requireChecks', 'features', 'id', 'description', 'paths', 'criteria', 'kind', 'check', 'expect', 'mutates', 'testDataPrefix', 'cleanup', 'evidence', 'retries'];
const QA_DEFAULTS = [['timeoutMinutes', '30'], ['retries', '2'], ['mutates', 'false']];
const QA_KINDS = ['command', 'http', 'n8n'];
const COMMAND_EXIT_CONTRACT = [/exit 0\b[^\n]*assertion passed/i, /exit 1\b[^\n]*assertion failed/i, /any other exit[^\n]*timeout[^\n]*environment error/i];
const STATUS_EXITS = [['0', 'deployed', /deployed/i], ['1', 'failed', /failed/i], ['2', 'pending or not found', /pending or not found/i]];
const STATUS_JSON_KEYS = ['sha', 'run_url', 'status'];
const REDACTION_ITEMS = [['Authorization', /\bAuthorization\b/], ['Cookie', /(?<!Set-)\bCookie\b/], ['Set-Cookie', /Set-Cookie/], ['x-api-key', /x-api-key/i], ['bearer', /bearer/i], ['JWT', /eyJ/], ['credential values', /values of[^.\n]*credential/i], ['env dumps', /env dumps?/i]];
const PREFLIGHT_ITEMS = [['allowedHosts', /`allowedHosts`/], ['denyPatterns', /`denyPatterns`/], ['env names', /variable names/i], ['blocked before any request', /blocked[^.\n]*before any request/i]];
const VERDICT_ITEMS = [['PASS', /\bPASS\b/], ['FAIL', /\bFAIL\b/], ['INCONCLUSIVE', /\bINCONCLUSIVE\b/], ['aggregation FAIL > INCONCLUSIVE > PASS', /overall verdict[^\n]*FAIL if any[^\n]*else INCONCLUSIVE[^\n]*else PASS/i]];

const qaSection = (text, n) => section(text, new RegExp(`^##\\s+${n}\\.\\s`));
const fieldRow = (schema, key) => schema.split('\n').find((l) => l.startsWith(`| \`${key}\` |`)) ?? '';
const backticked = (line) => [...line.matchAll(/`([^`]+)`/g)].map((m) => m[1]);

/** Missing elements of qa-verification.md, in reading order. */
function qaDocProblems(text) {
  const p = [];
  for (const h of QA_HEADINGS) {
    if (!new RegExp(`^##\\s+${h.replace('.', '\\.')}`, 'm').test(text)) p.push(`no heading "${h}"`);
  }
  const schema = qaSection(text, 2);
  for (const key of QA_SCHEMA_KEYS) {
    if (!schema.includes(`\`${key}\``)) p.push(`schema lacks ${key}`);
  }
  for (const [key, value] of QA_DEFAULTS) {
    if (!new RegExp(`\\bdefault\\b[^\\n]*\\b${value}\\b`, 'i').test(fieldRow(schema, key))) p.push(`no default ${key} ${value}`);
  }
  if (!text.includes('## Runtime Criteria') || !text.includes('Runtime criteria: none')) p.push('no runtime-criterion marker');
  if (!/names only[^\n]*(never|not)[^\n]*values/i.test(fieldRow(schema, 'credentials.env'))) p.push('credentials are not names only');
  const kindLine = fieldRow(schema, 'kind');
  const kinds = [...new Set(backticked(kindLine).filter((k) => k !== 'kind'))].sort();
  if (JSON.stringify(kinds) !== JSON.stringify(QA_KINDS)) p.push('kinds are not exactly http, command and n8n');
  if (!/`n8n`[^\n]*reserved/.test(kindLine)) p.push('n8n is not marked reserved');
  if (!COMMAND_EXIT_CONTRACT.every((re) => re.test(schema))) p.push('no command exit contract');
  const deploy = qaSection(text, 4);
  for (const [code, meaning, re] of STATUS_EXITS) {
    const line = deploy.split('\n').find((l) => new RegExp(`\\bexit ${code}\\b`).test(l)) ?? '';
    if (!re.test(line)) p.push(`statusCommand exit ${code} is not ${meaning}`);
  }
  for (const key of STATUS_JSON_KEYS) {
    if (!new RegExp(`"${key}"\\s*:`).test(deploy)) p.push(`statusCommand JSON lacks ${key}`);
  }
  const redaction = qaSection(text, 7);
  for (const [item, re] of REDACTION_ITEMS) {
    if (!re.test(redaction)) p.push(`redaction lacks ${item}`);
  }
  const preflight = qaSection(text, 5);
  for (const [item, re] of PREFLIGHT_ITEMS) {
    if (!re.test(preflight)) p.push(`preflight lacks ${item}`);
  }
  const verdicts = qaSection(text, 8);
  for (const [item, re] of VERDICT_ITEMS) {
    if (!re.test(verdicts)) p.push(`verdicts lack ${item}`);
  }
  return p;
}

const qaDoc = () => (fs.existsSync(path.join(PLUGIN_ROOT, QA_DOC)) ? read(QA_DOC) : '');

test('qa-verification.md defines map schema v1, defaults, the runtime-criterion marker and the command exit contract (REQ-001 S1, S3, S4)', () => {
  assert.deepEqual(qaDocProblems(qaDoc()), []);
});

test('negative: a qa-verification copy without allowedHosts, mutates or the runtime-criterion marker names each (REQ-001 S2)', () => {
  const doc = qaDoc();
  const schema = qaSection(doc, 2);
  const withoutKeys = doc.replace(schema, schema.replaceAll('`allowedHosts`', 'hosts').replaceAll('`mutates`', 'writes'));
  const withoutMarker = doc.replaceAll('## Runtime Criteria', 'Runtime table');
  assert.deepEqual(qaDocProblems(withoutKeys), ['schema lacks allowedHosts', 'schema lacks mutates', 'no default mutates false']);
  assert.deepEqual(qaDocProblems(withoutMarker), ['no runtime-criterion marker']);
});

test('qa-verification.md defines the statusCommand contract: exit 0/1/2 and JSON sha, run_url, status (REQ-002 S1)', () => {
  assert.notEqual(qaSection(qaDoc(), 4), '', 'no §4 Deploy confirmation');
  assert.deepEqual(qaDocProblems(qaDoc()).filter((x) => x.startsWith('statusCommand')), []);
});

test('negative: a qa-verification copy where exit 2 means failed is flagged (REQ-002 S2)', () => {
  const doc = qaDoc();
  const exit2 = qaSection(doc, 4).split('\n').find((l) => /\bexit 2\b/.test(l));
  assert.ok(exit2, 'no exit 2 line in §4');
  const broken = doc.replace(exit2, exit2.replace(/pending or not found/i, 'failed'));
  assert.deepEqual(qaDocProblems(broken), ['statusCommand exit 2 is not pending or not found']);
});

test('negative: a redaction list without Set-Cookie or the JWT pattern names the missing item (REQ-003 S4)', () => {
  const doc = qaDoc();
  const redaction = qaSection(doc, 7);
  assert.notEqual(redaction, '', 'no §7 Redaction');
  const broken = doc.replace(redaction, redaction.replaceAll('Set-Cookie', 'X-Trace').replaceAll('eyJ', 'abc'));
  assert.deepEqual(qaDocProblems(broken), ['redaction lacks Set-Cookie', 'redaction lacks JWT']);
});

const RECIPE_COMMANDS = [
  ['gh run list', /gh run list\b/],
  ['gh run watch --exit-status', /gh run watch[^`\n]*--exit-status/],
  ['git merge-base --is-ancestor', /git merge-base --is-ancestor/],
  ['gh pr view ... mergeCommit', /gh pr view[^`\n]*mergeCommit/],
];
const lineWith = (text, ...res) => text.split('\n').some((l) => res.every((re) => re.test(l)));

/** Missing parts of the §4 GitHub Actions recipe, Deploy signal and optional gates. */
function qaRecipeProblems(deploy) {
  const p = [];
  for (const [name, re] of RECIPE_COMMANDS) {
    if (!re.test(deploy)) p.push(`recipe lacks ${name}`);
  }
  if (!lineWith(deploy, /\b(poll|watch)/i, /until `timeoutMinutes`/)) p.push('recipe is not bounded by timeoutMinutes');
  if (!lineWith(deploy, /each Bash call at most 9 minutes/i, /limit is 10/i)) p.push('recipe does not keep each Bash call under 10 minutes');
  if (!lineWith(deploy, /Deploy signal/, /skips polling/i)) p.push('Deploy signal does not skip polling');
  if (!lineWith(deploy, /Deploy signal/, /exactly one status confirmation/i)) p.push('Deploy signal gets no status confirmation');
  if (!lineWith(deploy, /Deploy signal for another env/i, /preflight violation/i, /blocked/)) p.push('a signal for another env is not a preflight violation');
  if (!lineWith(deploy, /`pathFilter`/, /no run/i, /not applicable, not pending/i)) p.push('pathFilter without a run is not "not applicable"');
  if (!lineWith(deploy, /`versionProbe`/, /`requireChecks`/, /optional/i, /neither is consulted/i)) p.push('versionProbe or requireChecks is not optional');
  const redCheck = lineWith(deploy, /required check/i, /\b(red|failed)\b/i, /INCONCLUSIVE, blocked/);
  const probeMismatch = lineWith(deploy, /mismatch/i, /INCONCLUSIVE, blocked/);
  if (!redCheck || !probeMismatch) p.push('versionProbe mismatch or red required check is not INCONCLUSIVE/blocked');
  return p;
}

const qaDeploy = () => qaSection(qaDoc(), 4);

test('qa-verification §4 names gh run list, gh run watch --exit-status, merge-base --is-ancestor and gh pr view mergeCommit, bounded by timeoutMinutes in Bash calls under 10 minutes (REQ-002 S3, REQ-010 S1)', () => {
  assert.deepEqual(qaRecipeProblems(qaDeploy()).filter((x) => x.startsWith('recipe')), []);
});

test('§4: the Deploy signal skips polling but gets one status confirmation; a signal for another env is a preflight violation (REQ-002 S4, REQ-011 S3)', () => {
  const deploy = qaDeploy();
  assert.deepEqual(qaRecipeProblems(deploy).filter((x) => /signal/i.test(x)), []);
  const trusting = deploy.replace(/exactly one status confirmation/gi, 'no confirmation');
  assert.ok(qaRecipeProblems(trusting).includes('Deploy signal gets no status confirmation'));
});

test('§4: a pathFilter workflow without a run is not applicable, not pending (REQ-010 S3)', () => {
  const deploy = qaDeploy();
  assert.deepEqual(qaRecipeProblems(deploy).filter((x) => x.startsWith('pathFilter')), []);
  const waiting = deploy.replace(/not applicable, not pending/gi, 'pending');
  assert.ok(qaRecipeProblems(waiting).includes('pathFilter without a run is not "not applicable"'));
});

test('negative: a §4 recipe without the squash fallback or the ancestor check is flagged (REQ-010 S1)', () => {
  const deploy = qaDeploy();
  const broken = deploy.replaceAll('git merge-base --is-ancestor', 'a lookup').replaceAll('mergeCommit', 'the merge');
  assert.deepEqual(qaRecipeProblems(broken), ['recipe lacks git merge-base --is-ancestor', 'recipe lacks gh pr view ... mergeCommit']);
});

test('§4: versionProbe and requireChecks are optional and not consulted when absent; a mismatch or a red check is INCONCLUSIVE/blocked (REQ-012 S2, S3)', () => {
  const deploy = qaDeploy();
  assert.deepEqual(qaRecipeProblems(deploy).filter((x) => /versionProbe/.test(x)), []);
  const failing = deploy.replaceAll('INCONCLUSIVE, blocked', 'FAIL');
  assert.ok(qaRecipeProblems(failing).includes('versionProbe mismatch or red required check is not INCONCLUSIVE/blocked'));
});

const QA_CHECK_HEADINGS = ['3. Runtime criteria and selection', '6. Running checks'];
const SELECTION_ITEMS = [
  ['marker', (s) => s.includes('## Runtime Criteria') && s.includes('Runtime criteria: none')],
  ['selection by table and paths', (s) => lineWith(s, /Runtime Criteria/, /`paths`/, /changed files/i)],
  ['gap', (s) => lineWith(s, /no feature entry/i, /\bgap\b/i, /needs_input/)],
];
const CHECK_ITEMS = [
  ['per-request host guard', (s) => lineWith(s, /guard/i, /before each request/i, /§5/)],
  ['non-mutating methods GET, HEAD, OPTIONS', (s) => lineWith(s, /other than GET, HEAD or OPTIONS\b/, /`mutates: true`/)],
  ['mutates: true with testDataPrefix and cleanup', (s) => lineWith(s, /`mutates: true`/, /`testDataPrefix`/, /`cleanup`/, /not run/i)],
  ['cleanup before and after', (s) => lineWith(s, /cleanup/i, /before the check/i, /after it/i, /whatever the result/i)],
  ['cleanup failure keeps the verdict', (s) => lineWith(s, /cleanup failure/i, /verdict/i, /unchanged/i)],
  ['retries default 2 with backoff', (s) => lineWith(s, /retries/i, /default 2/i, /10 s then 30 s/)],
  ['environment errors only', (s) => lineWith(s, /retries/i, /environment errors only/i)],
  ['assertion failure not retried', (s) => lineWith(s, /assertion failure/i, /without retry/i)],
  ['retries separate from maxRounds', (s) => lineWith(s, /retries/i, /`maxRounds`/, /not rework rounds/i)],
  ['n8n reserved, runs through a command check', (s) => lineWith(s, /`n8n`/, /reserved/i, /command check/i)],
  ['health probe', (s) => lineWith(s, /`health`/, /exit 1/, /FAIL/, /INCONCLUSIVE/)],
];

/** Missing parts of §3 (runtime criteria and selection) and §6 (running checks). */
function qaChecksProblems(text) {
  const p = [];
  for (const h of QA_CHECK_HEADINGS) {
    if (!new RegExp(`^##\\s+${h.replace('.', '\\.')}`, 'm').test(text)) p.push(`no heading "${h}"`);
  }
  const selection = qaSection(text, 3);
  for (const [item, holds] of SELECTION_ITEMS) {
    if (!holds(selection)) p.push(`§3 lacks ${item}`);
  }
  const checks = qaSection(text, 6);
  for (const [item, holds] of CHECK_ITEMS) {
    if (!holds(checks)) p.push(`§6 lacks ${item}`);
  }
  return p;
}

const isSelectionProblem = (x) => x.startsWith('§3') || x.includes('"3.');
const MUTATION_ITEM = /methods|mutates|cleanup/;

test('qa-verification §6: retries absorb only environment errors, assertion failures are not retried, retries are per check and separate from maxRounds; FAIL > INCONCLUSIVE > PASS (REQ-016 S4, S5)', () => {
  assert.deepEqual(qaChecksProblems(qaDoc()).filter((x) => !isSelectionProblem(x)), []);
  assert.deepEqual(qaDocProblems(qaDoc()).filter((x) => /aggregation/.test(x)), []);
});

test('negative: a §6 copy that retries assertion failures is flagged (REQ-016)', () => {
  const doc = qaDoc();
  const checks = qaSection(doc, 6);
  const broken = doc.replace(checks, checks.replace(/environment errors only/gi, 'any failure').replace(/without retry/gi, 'after its retries'));
  assert.deepEqual(qaChecksProblems(broken), ['§6 lacks environment errors only', '§6 lacks assertion failure not retried']);
});

test('§6: a method other than GET/HEAD/OPTIONS needs mutates: true with testDataPrefix and cleanup; cleanup runs before and after regardless of the result; a cleanup failure does not change the verdict (REQ-015)', () => {
  assert.deepEqual(qaChecksProblems(qaDoc()).filter((x) => MUTATION_ITEM.test(x)), []);
});

test('negative: a §6 copy allowing an unmarked POST is flagged (REQ-015 S2)', () => {
  const doc = qaDoc();
  const checks = qaSection(doc, 6);
  const broken = doc.replace(checks, checks.replaceAll('GET, HEAD or OPTIONS', 'GET, HEAD, OPTIONS or POST'));
  assert.deepEqual(qaChecksProblems(broken), ['§6 lacks non-mutating methods GET, HEAD, OPTIONS']);
});

test('§3: runtime criteria come from the plan marker; selection is table features plus path-matched features; an uncovered criterion is a gap (REQ-013)', () => {
  assert.deepEqual(qaChecksProblems(qaDoc()).filter(isSelectionProblem), []);
});

const QA_DOC_HEADINGS = ['0. Who reads what', '1. Enabling', '2. Verification map schema v1', '3. Runtime criteria and selection', '4. Deploy confirmation', '5. Preflight', '6. Running checks', '7. Redaction', '8. Verdicts', '9. Report', '10. Environment preconditions'];
const QA_DOC_LIMITS = { words: cap('qa-doc-words'), chars: cap('qa-doc-chars') };

/** Missing or out-of-order §0-§10 headings and budget overruns of qa-verification.md. */
function qaOutlineProblems(text) {
  const p = [];
  const headings = text.split('\n').filter((l) => /^##\s+\d+\.\s/.test(l)).map((l) => l.replace(/^##\s+/, ''));
  for (const h of QA_DOC_HEADINGS) {
    if (!headings.includes(h)) p.push(`no heading "${h}"`);
  }
  const present = headings.filter((h) => QA_DOC_HEADINGS.includes(h));
  if (JSON.stringify(present) !== JSON.stringify(QA_DOC_HEADINGS.filter((h) => present.includes(h)))) p.push('headings out of order');
  const words = text.split(/\s+/).filter(Boolean).length;
  if (words > QA_DOC_LIMITS.words) p.push(`qa-verification.md has ${words} words (max ${QA_DOC_LIMITS.words})`);
  if (text.length > QA_DOC_LIMITS.chars) p.push(`qa-verification.md has ${text.length} chars (max ${QA_DOC_LIMITS.chars})`);
  return p;
}

test('qa-verification.md has sections §0-§10 and stays within 2,400 words / 18,000 chars', () => {
  assert.deepEqual(qaOutlineProblems(qaDoc()), []);
});

test('§10 says the plugin does not guarantee prod isolation and names QA-only credentials and an egress allowlist as the guarantee the environment owns (REQ-003 S2)', () => {
  assert.deepEqual(preconditionProblems(qaSection(qaDoc(), 10)), []);
  assert.deepEqual(overclaimProblems(qaDoc()), []);
});

test('negative: a qa-verification copy claiming the plugin guarantees prod is never reached is flagged (REQ-003 S3)', () => {
  const doc = qaDoc();
  const claim = 'The plugin guarantees that prod is never reached.';
  const withClaim = `${doc}\n${claim}`;
  assert.deepEqual(overclaimProblems(withClaim), [`line ${withClaim.split('\n').length}: ${claim}`]);
  const preconditions = qaSection(doc, 10);
  assert.ok(preconditions.includes('does not guarantee'), 'no "does not guarantee" in §10');
  const boasting = doc.replace(preconditions, preconditions.replaceAll('does not guarantee', 'guarantees'));
  assert.ok(overclaimProblems(boasting).length > 0, 'an isolation guarantee in §10 is not flagged');
  assert.deepEqual(preconditionProblems(qaSection(boasting, 10)), ['preconditions lack "does not guarantee"']);
});

test('negative: a qa-verification copy over the word budget is flagged', () => {
  const doc = qaDoc();
  const docWords = doc.split(/\s+/).filter(Boolean).length;
  const padded = `${doc}${' a'.repeat(Math.max(1, QA_DOC_LIMITS.words + 1 - docWords))}`;
  const words = padded.split(/\s+/).filter(Boolean).length;
  assert.deepEqual(qaOutlineProblems(padded), [`qa-verification.md has ${words} words (max ${QA_DOC_LIMITS.words})`]);
});

// ---- qa-verify map-key parity: every key a case map uses is documented in §2 ----

const blockKeys = (yaml) => [...yaml.matchAll(/^\s*(?:-\s+)?([A-Za-z][\w-]*):/gm)].map((m) => m[1]);
const FENCED_YAML = /^```yaml\n([\s\S]*?)^```/gm;
const yamlBlocks = (markdown) => [...markdown.matchAll(FENCED_YAML)].map((m) => m[1]);

/** Block-level keys of the maps that §2 names neither as a backticked key nor in its yaml example. */
function mapKeyParityProblems(docSection2, mapTexts) {
  const prose = docSection2.replace(/^```[\s\S]*?^```/gm, '');
  const documented = new Set([...backticked(prose), ...yamlBlocks(docSection2).flatMap(blockKeys)]);
  const used = new Set(mapTexts.flatMap(blockKeys));
  return [...used].filter((k) => !documented.has(k)).sort();
}

function caseMapTexts() {
  const casesDir = path.join(PLUGIN_ROOT, 'evals/cases');
  return fs.readdirSync(casesDir, { recursive: true })
    .filter((rel) => /(^|\/)overlay\/(.+\/)?maps\/[^/]+\.yaml$/.test(rel))
    .map((rel) => fs.readFileSync(path.join(casesDir, rel), 'utf8'));
}

test('qa-verification.md documents deploy.pollSeconds in §2 (REQ-020 S1)', () => {
  const row = fieldRow(qaSection(qaDoc(), 2), 'pollSeconds');
  assert.match(row, /`pollSeconds`/);
  assert.match(row, /statusCommand/);
});

test('every block-level key of the case maps is documented in qa-verification.md §2 (REQ-020 S2)', () => {
  const maps = caseMapTexts();
  assert.ok(maps.length > 0, 'no case maps found under evals/cases/*/overlay');
  assert.deepEqual(mapKeyParityProblems(qaSection(qaDoc(), 2), maps), []);
});

test('negative: a map with an undocumented deploy.zqSyntheticKey is reported (REQ-020 S3)', () => {
  const problems = mapKeyParityProblems(qaSection(qaDoc(), 2), ['deploy:\n  zqSyntheticKey: 1\n']);
  assert.ok(problems.includes('zqSyntheticKey'), `zqSyntheticKey not reported: ${JSON.stringify(problems)}`);
});

// ---- qa-verify single source: the map schema, statusCommand exit contract and deploy recipe live only in qa-verification.md ----

const QA_REF = `\${CLAUDE_PLUGIN_ROOT}/${QA_DOC}`;
// Coordinator skills name the doc in plain-path form (no ${...} tokens there), so they are not READ_REF readers.
const QA_DOC_READERS = ['agents/qa-verifier.md', 'agents/archivist.md', 'agents/verifier.md', 'agents/planner.md', 'agents/initializer.md'];
// Block signatures, not single key names, because readers such as qa-verifier.md must still name a key or two (its mutating-check rule).
const QA_SCHEMA_BLOCK_KEYS = ['baseUrls', 'allowedHosts', 'denyPatterns', 'statusCommand', 'versionProbe', 'requireChecks', 'testDataPrefix', 'timeoutMinutes'];
const STATUS_EXIT_CONTRACT_RE = /exit (code )?2[^.\n]*(pending|not found)/i;
const DEPLOY_RECIPE_MARKERS = ['merge-base --is-ancestor', 'mergeCommit'];

/** Runtime md files (other than qa-verification.md) that restate its schema block, statusCommand exit contract or deploy recipe. */
function qaDuplicates(files, readFile) {
  return files.filter((f) => f !== QA_DOC).flatMap((f) => {
    const t = readFile(f);
    const p = [];
    const keysPerBlock = mdBlocks(t).map((b) => QA_SCHEMA_BLOCK_KEYS.filter((k) => new RegExp(`\\b${k}\\b`).test(b)).length);
    const most = Math.max(0, ...keysPerBlock);
    if (most >= 3) p.push(`${f}: names ${most} schema keys in one block`);
    if (STATUS_EXIT_CONTRACT_RE.test(t)) p.push(`${f}: restates the statusCommand exit contract`);
    if (DEPLOY_RECIPE_MARKERS.every((m) => t.includes(m))) p.push(`${f}: restates the deploy recipe`);
    return p;
  });
}

/** Blank-line paragraphs, with each fenced block kept whole. */
function mdBlocks(text) {
  const blocks = [];
  let current = [];
  let inFence = false;
  for (const line of text.split('\n')) {
    if (line.trimStart().startsWith('```')) inFence = !inFence;
    if (!inFence && line.trim() === '') {
      if (current.length) blocks.push(current.join('\n'));
      current = [];
    } else {
      current.push(line);
    }
  }
  if (current.length) blocks.push(current.join('\n'));
  return blocks;
}

/** QA contract readers whose READ_REF to qa-verification.md is missing or does not resolve. */
function qaRefProblems(files, readFile) {
  return files.flatMap((f) => {
    const refs = [...new Set(extractReadRefs(readFile(f)).map((r) => r.path))];
    const unresolved = refs.filter((r) => r.includes('qa-verification') && !exists(r)).map((r) => `${f}: unresolved READ_REF ${r}`);
    return refs.includes(QA_DOC) ? unresolved : [`${f}: no READ_REF to ${QA_DOC}`, ...unresolved];
  });
}

test('the map schema and the statusCommand exit table live only in qa-verification.md (REQ-004 S1)', () => {
  assert.deepEqual(qaDuplicates(listRuntimeMd(), read), []);
});

test('negative: a qa-verifier copy that inlines the statusCommand 0/1/2 table is flagged (REQ-004 S2)', () => {
  const agent = read('agents/qa-verifier.md');
  const exitTable = 'statusCommand exit codes:\n\n| exit | meaning |\n|---|---|\n| exit 0 | deployed |\n| exit 1 | failed |\n| exit 2 | pending or not found |\n';
  const schemaBlock = '```yaml\nenvironment:\n  baseUrls: {app: https://qa.example.invalid}\n  allowedHosts: [qa.example.invalid]\n  denyPatterns: {hosts: ["*prod*"]}\n```\n';
  const recipe = 'Accept a run whose SHA passes `git merge-base --is-ancestor`; after a squash merge use `gh pr view --json mergeCommit`.\n';
  assert.deepEqual(qaDuplicates(['agents/qa-verifier.md'], () => agent), []);
  assert.deepEqual(qaDuplicates(['agents/qa-verifier.md'], () => `${agent}\n${exitTable}`), ['agents/qa-verifier.md: restates the statusCommand exit contract']);
  assert.deepEqual(qaDuplicates(['agents/qa-verifier.md'], () => `${agent}\n${schemaBlock}`), ['agents/qa-verifier.md: names 3 schema keys in one block']);
  assert.deepEqual(qaDuplicates(['agents/qa-verifier.md'], () => `${agent}\n${recipe}`), ['agents/qa-verifier.md: restates the deploy recipe']);
});

test('agents that use the QA contract carry the qa-verification.md READ_REF; a copy pointing at qa-verification.mdx is unresolved (REQ-004 S3)', () => {
  assert.deepEqual(qaRefProblems(QA_DOC_READERS, read), []);
  const mdx = read('agents/qa-verifier.md').replaceAll(QA_REF, `${QA_REF}x`);
  assert.deepEqual(qaRefProblems(['agents/qa-verifier.md'], () => mdx), [
    `agents/qa-verifier.md: no READ_REF to ${QA_DOC}`,
    `agents/qa-verifier.md: unresolved READ_REF ${QA_DOC}x`,
  ]);
});
