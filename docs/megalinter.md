# In MegaLinter, pre-commit and other linters

`diasso-scan lint .` prints one line for each place where your code calls an AI model that has stopped or stops in the next 90 days:

```
src/app.py:6: model-end-date gpt-4o: OpenAI stops serving gpt-4o on the OpenAI API on 2027-01-14. OpenAI names gpt-6-luna as the replacement.
```

It exits with 1 if it prints something and with 0 if it doesn't. It writes no report files. Tests and examples don't count.

- `--days 30` only shows the ones that stop in the next 30 days.
- `--format sarif` prints SARIF.

## MegaLinter

Add this to `.mega-linter.yml`:

```yaml
PLUGINS:
  - https://raw.githubusercontent.com/diasso-dev/diasso-scan/main/mega-linter-plugin-diasso-scan/diasso-scan.megalinter-descriptor.yml
ENABLE_LINTERS:
  - AI_DIASSO_SCAN
```

If you already have a list in `ENABLE_LINTERS`, just add the name to it. Without that list MegaLinter runs the plugin anyway.

To see it without failing the build, set `AI_DIASSO_SCAN_DISABLE_ERRORS: true`.

### Skip a folder

```yaml
AI_DIASSO_SCAN_ARGUMENTS: "--ignore old,examples/*"
```

## pre-commit

```yaml
repos:
  - repo: https://github.com/diasso-dev/diasso-scan
    rev: v0.5.49
    hooks:
      - id: diasso-scan-lint
```
