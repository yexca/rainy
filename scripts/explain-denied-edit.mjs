// Claude Code PreToolUse hook: gives a reason when a call edits a guardrail file.
// The Edit(...) deny rules in .claude/settings.json are the enforcement and carry
// no message of their own. This hook only explains them, so it fails open.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

function deniedPaths() {
  const settings = JSON.parse(
    fs.readFileSync(path.join(root, ".claude", "settings.json"), "utf8"),
  );
  return (settings.permissions?.deny ?? []).flatMap((rule) => {
    const match = /^Edit\(\/(.+?)\)$/u.exec(rule);
    return match ? [match[1]] : [];
  });
}

const covers = (rule, file) =>
  rule.endsWith("/**") ? file.startsWith(rule.slice(0, -2)) : file === rule;

// Paths a shell command writes to: redirections, `sed -i`, and `tee`. The shell is
// only split roughly; a miss leaves the plain deny rule without a reason.
function writtenPaths(command) {
  return command.split(/&&|\|\||[;|\n]/u).flatMap((segment) => {
    const redirects = [...segment.matchAll(/>{1,2}\s*["']?([^\s"'&>]+)/gu)].map(
      (match) => match[1],
    );
    const edits = /^\s*(?:sed\s+(?:\S+\s+)*?(?:-[a-zA-Z]*i|--in-place)|tee\b)/u;
    const words = edits.test(segment)
      ? segment.split(/\s+/u).map((word) => word.replace(/^["']|["']$/gu, ""))
      : [];
    return [...redirects, ...words];
  });
}

function relative(file, cwd) {
  // Git Bash spells C:\dir as /c/dir.
  const native =
    process.platform === "win32"
      ? file.replace(/^\/([a-zA-Z])\//u, "$1:/")
      : file;
  return path
    .relative(root, path.resolve(cwd, native))
    .split(path.sep)
    .join("/");
}

try {
  const { tool_input: input = {}, cwd = root } = JSON.parse(
    fs.readFileSync(0, "utf8"),
  );
  const targets = input.command
    ? writtenPaths(input.command)
    : [input.file_path ?? input.notebook_path].filter(Boolean);
  const rules = deniedPaths();
  const blocked = [
    ...new Set(
      targets
        .map((file) => relative(file, cwd))
        .filter((file) => rules.some((rule) => covers(rule, file))),
    ),
  ];
  if (blocked.length > 0) {
    console.log(
      JSON.stringify({
        hookSpecificOutput: {
          hookEventName: "PreToolUse",
          permissionDecision: "deny",
          permissionDecisionReason:
            `${blocked.join(", ")} is a guardrail file that a person changes ` +
            "(deny rule in .claude/settings.json; see Guardrail Files in " +
            "docs/development/ci.md). Do not edit it another way. Finish the " +
            "other edits separately and tell the user the exact change to make.",
        },
      }),
    );
  }
} catch {
  // The deny rules still apply without an explanation.
}
