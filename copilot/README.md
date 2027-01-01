# Diasso Scan for GitHub Copilot

Copilot often suggests a model that is off already. With this plugin it looks up the end date first. It can also list the AI models and vendors your repo calls, with the file and line.

It runs [diasso-scan](https://github.com/diasso-dev/diasso-scan) on your machine, so you need [uv](https://docs.astral.sh/uv/). Your code isn't sent anywhere.

Try asking:

- Is gpt-4o still fine to use?
- Which AI models does this repo call, and does one of them stop soon?
