# Bitbucket, Azure DevOps, Jenkins, CircleCI and Buildkite

There's no plugin for these. The scanner is on PyPI and there's a Docker image, so any job with Python or Docker can run it. GitHub has [its own Action](github-action.md) and GitLab has [a component](gitlab-ci.md).

First commit a list of the vendors you already use. The scan stops with an error if that file isn't there.

```sh
uvx diasso-scan . --out /tmp/ai-vendors
mkdir -p .ci && cp /tmp/ai-vendors/ai-subprocessors.json .ci/
```

Keep the name `ai-subprocessors.json`. The scan skips a file with that name, but it would read a renamed copy as part of your code.

After that, the job exits 3 when the code starts calling a vendor that isn't in the file.

## Bitbucket Pipelines

```yaml
# bitbucket-pipelines.yml
image: python:3.12-slim
pipelines:
  pull-requests:
    '**':
      - step:
          name: AI vendors
          script:
            - pip install -q diasso-scan==0.5.47
            - diasso-scan . --out ai-vendors --diff .ci/ai-subprocessors.json --fail-on-added
          artifacts:
            upload:
              - name: ai-vendors
                type: scoped
                paths:
                  - ai-vendors/**
                capture-on: always
```

## Azure DevOps

```yaml
# azure-pipelines.yml
pool:
  vmImage: ubuntu-latest
steps:
  - script: pipx run diasso-scan==0.5.47 . --out ai-vendors --diff .ci/ai-subprocessors.json --fail-on-added
    displayName: AI vendors
  - publish: ai-vendors
    artifact: ai-vendors
    condition: always()
```

Microsoft's Ubuntu images come with `pipx`. On your own agent, install it first. With Azure Repos, add this pipeline as a build validation policy on your main branch, or it won't run on pull requests. `publish` doesn't work on Azure DevOps Server. Use the Publish Build Artifacts task there.

## Jenkins

```groovy
// Jenkinsfile
pipeline {
  agent { docker { image 'python:3.12-slim' } }
  stages {
    stage('AI vendors') {
      steps {
        sh '''
          python -m venv /tmp/ds
          /tmp/ds/bin/pip install -q diasso-scan==0.5.47
          /tmp/ds/bin/diasso-scan . --out ai-vendors --diff .ci/ai-subprocessors.json --fail-on-added
        '''
      }
    }
  }
  post { always { archiveArtifacts artifacts: 'ai-vendors/**', allowEmptyArchive: true } }
}
```

This needs the Docker Pipeline plugin. On an agent that already has Python 3, use `agent any` and `python3`.

## CircleCI

```yaml
# .circleci/config.yml
version: 2.1
jobs:
  ai-vendors:
    docker:
      - image: cimg/python:3.12
    steps:
      - checkout
      - run: pip install -q diasso-scan==0.5.47
      - run: diasso-scan . --out ai-vendors --diff .ci/ai-subprocessors.json --fail-on-added
      - store_artifacts:
          path: ai-vendors
workflows:
  checks:
    jobs: [ai-vendors]
```

## Buildkite

```yaml
# .buildkite/pipeline.yml
steps:
  - label: AI vendors
    command: >-
      docker run --rm -u "$$(id -u):$$(id -g)" -v "$$PWD:/src"
      registry.gitlab.com/diasso-dev1/diasso-scan:v0.5.47
      . --out ai-vendors --diff .ci/ai-subprocessors.json --fail-on-added
    artifact_paths: ai-vendors/**
```

The agent needs Docker. The double `$$` is for Buildkite, which would otherwise fill in the variable when it uploads the pipeline.

## Good to know

The job reads the baseline from the branch it checks out, so a pull request could add a vendor and edit the baseline together. Require a review on `.ci/ai-subprocessors.json`. When you accept a new vendor, copy the new `ai-subprocessors.json` over the old one.

We ran the Jenkinsfile on Jenkins 2.580.3 with two branches. The one that added a vendor failed and kept its reports. For the other four we checked the file against the vendor's own schema or CLI and ran the scan command in a container or on a Mac, but we haven't run them on the hosted services. If one needs a change, [tell us](https://github.com/diasso-dev/diasso-scan/issues).
