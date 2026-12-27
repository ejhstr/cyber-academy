---
version: "0.1.2"
level: auto
processes:
  design: copilot
  implementation: auto
  testing: auto
  documentation: auto
  review: auto
  deployment: copilot
---

This format is based on [AI-DECLARATION.md](https://ai-declaration.md/en/0.1.2/).

## Notes

- [Claude Code](https://claude.com/claude-code), by Anthropic, wrote the server, the interface, the labs,
  the lessons, the certification questions, the tests and the documentation.
- One person directs the work: they decide what to build, choose between the proposals, try the result
  and decide what gets published.
- Automatic tests check the code on every change, and that all the content loads. The labs were tested
  by solving them, and once a week GitHub builds and starts them all.
- No certified expert has reviewed the lessons and the questions, so they can contain mistakes. If one
  disagrees with an official source, trust the source and please
  [report it](https://github.com/ejhstr/cyber-academy/issues/new/choose).
