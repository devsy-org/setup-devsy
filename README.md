# Setup Devsy

Install the [Devsy](https://github.com/devsy-org/devsy) CLI in GitHub Actions and run commands in your project's dev container.

```yaml
- uses: actions/checkout@v4
- uses: devsy-org/setup-devsy@v1
  with:
    run: make test
```

The step builds the dev container, waits for the lifecycle commands up to `postStartCommand`, runs your command inside it, deletes the workspace and exits with your command's exit code.

Leave out `run` to only install the CLI and use it in later steps:

```yaml
- uses: devsy-org/setup-devsy@v1
- run: devsy --version
```

## Inputs

| Input       | Default               | Description                                                   |
| ----------- | --------------------- | ------------------------------------------------------------- |
| `version`   | `latest`              | Devsy release tag, such as `v1.35.0`                          |
| `run`       |                       | Shell command to run in the dev container                     |
| `workspace` | `.`                   | Project folder that holds the dev container configuration     |
| `args`      |                       | Extra [`devsy ci`](https://docs.devsy.sh) flags, one per line |
| `trust-untrusted-code` | `false`    | See [Trust](#trust)                                           |
| `token`     | `${{ github.token }}` | Token used to read release information                        |

```yaml
- uses: devsy-org/setup-devsy@v1
  with:
    run: npm test
    args: |
      --remote-env=CI=true
      --cache-from=ghcr.io/my-org/my-devcontainer
```

## Requirements

A Linux runner with Docker and Go 1.22 or later, such as GitHub's `ubuntu` runners. macOS runners can install the CLI, but GitHub's have no Docker.

The action downloads the gzip-compressed CLI when the release has one with a SHA-256 digest, and the uncompressed file otherwise. The installed executable is checked against the SHA-256 digest GitHub records for the uncompressed release file, and a compressed download is checked against its own digest too. If a check or the download fails, the step fails and no executable is left behind.

## Trust

A dev container configuration can run commands on the runner, and `devsy ci` [trusts](https://docs.devsy.sh) the repository it runs on. The `pull_request` event is safe to use for forks, because GitHub gives those jobs no secrets by default.

`pull_request_target`, `workflow_run` and `issue_comment` jobs can hold secrets. There the action stops before `run` when the pull request comes from a fork, and on every pull request comment. Set `trust-untrusted-code: true` only after you have reviewed the code.

If you only install Devsy and call `devsy workspace up` yourself, Devsy 1.36.0 and later needs `--trust` for a configuration that asks for access to the runner.
