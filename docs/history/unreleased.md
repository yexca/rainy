# Unreleased

Changes through v0.3.1 are summarized in [v0.3.1](v0.3.1.md).

<details>
<summary><strong>Operations And Deployment</strong></summary>

- The default `docker-compose.yml` sets a container memory limit
  (`RAINY_MEM_LIMIT`, default `1g`), a matching Go soft heap limit
  (`GOMEMLIMIT`, default `700MiB`), a 256-process cap,
  `no-new-privileges:true`, and `json-file` log rotation (3 × 10 MiB).

</details>
