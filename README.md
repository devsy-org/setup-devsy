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

The download is checked against the SHA-256 digest GitHub records for the release file.

`devsy ci` [trusts](https://docs.devsy.sh) the repository it runs on. Treat pull requests from people you don't know as you would any other workflow step that runs their code.
