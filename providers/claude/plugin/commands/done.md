---
description: Finish the session: checks, review and push (reeve done)
argument-hint: "[--draft]"
allowed-tools: Bash(reeve done:*)
disable-model-invocation: true
---
Run `reeve done $ARGUMENTS` with the Bash tool and a 10-minute timeout (`timeout: 600000`), and show its output as it is. If it exits with code 3: when it gives you a command that asks the human in this session, run exactly that command, then run `reeve done` again; when it doesn't, or the same approval is still missing after that, report what it printed and stop.
