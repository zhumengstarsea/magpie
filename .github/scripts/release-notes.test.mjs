import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isMoepie, parseNotes, render, summarize } from './release-notes.mjs';

const release = { tag_name: 'v0.1.19', target_commitish: 'a'.repeat(40),
  assets: [{ name: 'moepie-windows-amd64.exe' }] };

test('distinguish moepie and magpie even when the tag matches', () => {
  assert.ok(isMoepie(release));
  for (const diff of [{ assets: [{ name: 'magpie-windows-amd64.exe' }] },
    { target_commitish: 'main' }, { draft: true }, { prerelease: true }]) {
    assert.ok(!isMoepie({ ...release, ...diff }));
  }
});

const sample = '## Features\n- Sign in\n### Install\nOther URL\n<!-- lang:zh -->\n## 功能\n- 登录\n### 安装\n旧地址';
test('combine upstream releases by category, omit empty sections and install metadata', () => {
  const notes = [parseNotes(sample.replaceAll('\n', '\r\n')),
    parseNotes('## Improvements\n- Faster\n<!-- lang:zh -->\n## 改进\n- 提速')];
  assert.equal(render(notes, 0), '## Features\n- Sign in\n\n## Improvements\n- Faster');
  assert.equal(render(notes, 1), '## 功能\n- 登录\n\n## 改进\n- 提速');
});

test('reject raw commits, missing translations, missing bullets and wrong headings', () => {
  for (const bad of ['### Changes\n- gui: update', sample.replace('登录', 'Sign in'),
    sample.replace('登录', '登录\n- 更新'), sample.replace('## 功能', '### Moepie'),
    sample.replace('功能', '错误修复'), sample.replace('<!-- lang:zh -->', '')]) {
    assert.throws(() => parseNotes(bad));
  }
});

test('prefer Google and retry malformed output with Zhipu without forwarding credentials', async () => {
  const calls = [];
  const env = { GOOGLE_AI_API_KEY: 'google-test', ZHIPU_API_KEY: 'glm-test' };
  const result = await summarize('sign in', env, async (url, { headers }) => {
    calls.push([new URL(url).hostname, headers]);
    if (calls.length === 1) return { ok: true, json: () => ({ candidates: [
      { finishReason: 'STOP', content: { parts: [{ text: 'English only' }] } },
    ] }) };
    if (url.includes('googleapis')) return { status: 403 };
    return { ok: true, json: () => ({ choices: [{ finish_reason: 'stop', message: { content: sample } }] }) };
  });
  assert.equal(render([result], 1), '## 功能\n- 登录');
  assert.equal(calls.length, 3);
  assert.equal(calls[0][0], 'generativelanguage.googleapis.com');
  assert.equal(calls[0][1].Authorization, undefined);
  assert.equal(calls[2][0], 'open.bigmodel.cn');
  assert.equal(calls[2][1]['x-goog-api-key'], undefined);
  assert.equal(calls[2][1].Authorization, 'Bearer glm-test');
  await assert.rejects(summarize('sign in', {}), /No valid bilingual notes/);
});
