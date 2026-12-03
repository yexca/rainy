import assert from "node:assert/strict";
import test from "node:test";
import { writtenPaths } from "./explain-denied-edit.mjs";

const guard = ".github/workflows/ci.yml";

test("finds redirections, sed -i, and tee targets", () => {
  assert.ok(writtenPaths(`echo x > ${guard}`).includes(guard));
  assert.ok(writtenPaths(`echo x >> "${guard}"`).includes(guard));
  assert.ok(writtenPaths(`cat <<'EOF' > ${guard}\nname: x\nEOF`).includes(guard));
  assert.ok(writtenPaths(`sed -i 's/a/b/' ${guard}`).includes(guard));
  assert.ok(writtenPaths(`sed -i 's/a/b/' "${guard}"`).includes(guard));
  assert.ok(writtenPaths(`git diff | tee ${guard}`).includes(guard));
  assert.ok(writtenPaths(`make lint && echo x > ${guard}`).includes(guard));
});

test("ignores here-document bodies", () => {
  const commit = `git commit -F - <<'EOF'\nfix(ci): pin Node\n\n> ${guard} now pins Node\nEOF\ngit status`;
  assert.ok(!writtenPaths(commit).includes(guard));
  const tabs = `cat <<-END > notes.md\n\t> ${guard}\n\tEND`;
  assert.deepEqual(writtenPaths(tabs), ["notes.md"]);
});

test("ignores operators inside quotes", () => {
  assert.ok(!writtenPaths(`git commit -m "fix\n\n> ${guard} now pins Node"`).includes(guard));
  assert.ok(!writtenPaths(`grep -n '> ${guard}' docs/development/ci.md`).includes(guard));
  assert.ok(!writtenPaths(`echo "a; sed -i x ${guard}"`).includes(guard));
});

test("reads a here-string as a command, not a here-document", () => {
  assert.ok(writtenPaths(`cat <<< x > ${guard}`).includes(guard));
});
