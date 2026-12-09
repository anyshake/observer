# Contributing to AnyShake Observer

Thank you for helping improve AnyShake Observer. This guide explains how to report problems, how to submit changes, and the Contributor License Agreement (CLA) that applies to every contribution.

By taking part in this project, you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Reporting bugs and requesting features

- Search the [existing issues](https://github.com/anyshake/observer/issues) first.
- Use the issue templates. For a bug, include the Observer version, platform, hardware, relevant configuration with secrets removed, the logs around the first error, and steps to reproduce.
- Remove passwords, tokens, API keys and private hostnames from logs and screenshots before posting them.

**Do not report security vulnerabilities in public issues.** Follow [SECURITY.md](SECURITY.md) instead.

## Before you start a large change

For a new feature, a behaviour change or a large refactor, open an issue first and describe the approach. This avoids spending time on a change that does not fit the project. Small fixes, tests, documentation and translation corrections can go straight to a pull request.

## Development setup

[build/README.md](build/README.md) explains how to build Observer from source, including the frontend build that must run before the Go tests.

Before opening a pull request:

1. Run the Go tests:

   ```sh
   make test
   ```

2. If you changed the web interface, run the frontend linter and build:

   ```sh
   cd web/src
   npm run lint
   npm run build
   ```

3. Format Go code with `gofmt`, and keep `go.mod` and `go.sum` tidy with `go mod tidy`.

Add or update tests for the behaviour you change. A bug fix should include a test that fails without the fix.

## Pull requests

- Branch from `master` and open the pull request against `master`. Do not open a pull request from your fork's `master` branch.
- Keep each pull request focused on one change.
- Explain what changed and why, and link related issues, for example `Fixes #123`.
- If your change requires a matching change in another AnyShake repository, such as AnyShake Explorer, open or link the related issue there.
- Make sure continuous integration passes.

### Commit messages

Use the style already used in the history: a lower-case type prefix followed by a short imperative summary.

```text
fix: parse forwarder commands across TCP segments
feat: add Spanish (Mexico) translation
```

Common types are `feat`, `fix`, `refactor`, `test`, `docs` and `chore`.

### Translations

Translations live in `web/src/src/locales/`. A new language also needs an entry in `web/src/src/config/locale.tsx`. Use `en-US.json` as the reference for the available keys.

### Third-party code

Do not copy code, assets or data from other projects unless their licence allows it to be distributed under both the AGPLv3 and the commercial licence. If you include third-party material, say so in the pull request description and name its source and licence. If you are unsure, ask in the pull request before including it.

## Contributor License Agreement

AnyShake Observer is dual-licensed under the [AGPLv3](AGPLv3_LICENSE.txt) and a [commercial licence](COMMERCIAL_LICENSE.txt) offered by SensePlex Limited. To keep this possible, every contributor must accept the [AnyShake Contributor License Agreement](https://github.com/anyshake/legal/blob/master/CLA.md) before a pull request can be merged.

In short, the CLA:

- **lets you keep the copyright** in your contributions and grants SensePlex a licence to use them;
- allows SensePlex to distribute your contributions under both the AGPLv3 and commercial licences;
- commits SensePlex to keep making your contributions available under the AGPLv3 or another OSI-approved licence whenever it distributes them under a commercial licence;
- includes a patent licence for patents that your contribution necessarily infringes;
- asks you to confirm that you have the right to contribute the work.

Read the [CLA](https://github.com/anyshake/legal/blob/master/CLA.md) for the full terms. It is the legally binding text; this summary is not.

### How to sign

1. Open your pull request. A bot checks whether every commit author has signed.
2. If anyone has not signed, the bot posts a comment and the **CLA** check fails.
3. Each author who has not signed posts this sentence on the pull request, as a new comment on its own:

   ```text
   I have read the CLA Document and I hereby sign the CLA
   ```

   The comment must contain only this one line. The bot does not recognise the sentence if the comment has other lines, such as a greeting above it. Editing an existing comment does not count either; post a new one.

4. The check passes once every author has signed. If it does not update, comment `recheck`.

You only need to sign once per CLA version. Your signature then covers your later pull requests to this repository and to every other AnyShake repository distributed under both the AGPLv3 and a commercial licence. It does not apply to AnyShake repositories released under a single licence, such as the MIT License; those repositories do not ask you to sign.

### Things that commonly block the check

- **Unlinked commit email.** The bot identifies authors by their GitHub account. If a commit uses an email address that is not linked to your GitHub account, the bot cannot match it to you. Add the address to your GitHub account, or rewrite the commits with a linked address, for example your GitHub `noreply` address.
- **Co-authors.** Everyone whose name appears as a commit author must sign.
- **Work for an employer.** If your employer or school may own what you write, get its permission before contributing. If it needs a corporate agreement, contact anyshake@senseplex.net.

### Contributions made before the CLA

Contributions merged before the CLA was introduced are also covered once their authors sign, because the CLA applies to past contributions too. If you contributed before the CLA existed, the maintainers may ask you to sign it.

### What is recorded

Signing records your GitHub username and account ID, the pull request number and the time you signed. This record is publicly visible in the [anyshake/legal](https://github.com/anyshake/legal) repository, as is your signing comment on the pull request. Section 11 of the [CLA](https://github.com/anyshake/legal/blob/master/CLA.md) explains how this data is used.

## Questions

For questions about contributing, open an issue. For licensing questions, contact anyshake@senseplex.net.
