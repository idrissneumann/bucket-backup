# Bucket backup

A batch which sends a file to object storage buckets (i.e: S3 on AWS, GCS on GCP, object storage on Scaleway or OVH, MinIO on prem, etc), then removes the expired backups.

It's a CLI written in Go, delivered as a container which runs once and exits. It works with any object storage compatible with S3.

You'll find a tutorial on how to use it with ansible on the [comwork cloud documentation](https://doc.cloud.comwork.io/docs/tutorials/dbaas#backup-on-buckets).

## Table of content

[[_TOC_]]

## Git repositories

* Main repo: https://gitness.cwcloud.tech/oss/bucket-backup
* Github mirror: https://github.com/idrissneumann/bucket-backup.git
* Gitlab mirror: https://gitlab.com/cwcloudtech/bucket-backup.git

## Environment variables

* `BACKUP_LOCATION`: path to the file to back up (if it's a folder, archive it and compress it before with `zip`, `tar` or `gzip`)
* `FILE_NAME`: basename of the file to back up. Only its extension is used, for the name of the backup
* `BUCKET_ENDPOINT`: bucket endpoint url: `https://host` or `http://host:port`
* `BUCKET_ACCESS_KEY`: bucket access key
* `BUCKET_SECRET_KEY`: bucket secret key
* `BUCKET_NAME`: bucket name, optional when it's in the endpoint ([see below](#endpoints)). `my-bucket/my-folder` works too
* `BACKUP_FOLDER` (optional): folder of the backups in the bucket. Default: `backup-data`. When it's set and empty, the backups go to the root of the bucket and are never cleaned
* `DATE_FORMAT` (optional): backup date format, the one of the `date` command, in UTC. Default: `+%F`, which corresponds to `YYYY-MM-DD`
* `MAX_RETENTION` (optional): number of days to keep the backups. Default: `5` days
* `DISABLE_BACKUP` (optional): if set, whatever the value, disable the backup step
* `DISABLE_CLEAN` (optional): if set, whatever the value, disable the clean step
* `FAIL_ON_ERROR` (optional): if set, whatever the value, exit with `1` when something failed, and don't clean a bucket whose backup failed. By default the errors are only logged, and the exit code is `0`

The backup is written in `<bucket>/<BACKUP_FOLDER>/<date>.<extension>`, such as `my-bucket/backup-data/2026-12-30.zip`.

You can upload to several buckets using an increment suffix (the suffixes must be consecutive and start from `1`):
* `BUCKET_ENDPOINT_1`, `BUCKET_ACCESS_KEY_1`, `BUCKET_SECRET_KEY_1`, `BUCKET_NAME_1`
* `BUCKET_ENDPOINT_2`, `BUCKET_ACCESS_KEY_2`, `BUCKET_SECRET_KEY_2`, `BUCKET_NAME_2`
* etc

### Endpoints

On Scaleway and OVH, the endpoint can have the name of the bucket. It's rewritten, and `BUCKET_NAME` is ignored:

| `BUCKET_ENDPOINT` | Endpoint called | Bucket |
|---|---|---|
| `https://my-bucket.s3.fr-par.scw.cloud` | `https://s3.fr-par.scw.cloud` | `my-bucket` |
| `https://my-bucket.s3.gra.perf.cloud.ovh.net` | `https://s3.gra.perf.cloud.ovh.net` | `my-bucket` |

Any other endpoint is called as it is, and needs `BUCKET_NAME`.

### What is cleaned

The clean step removes everything in `BACKUP_FOLDER`, except:

* the objects whose name has the date of today or of one of the last `MAX_RETENTION` days, as a whole word: `db-2026-12-30.zip` but not `2026-12-30_db.zip`
* the objects whose name has a space
* the last object of the folder, even expired

So don't put anything else in this folder.

## Discord and Slack notifications

* `DISCORD_TOKEN` (optional): token of a Discord webhook, the part after `https://discord.com/api/webhooks/` (`{id}/{token}`). Disabled when it's empty (default) or `changeit`
* `DISCORD_USERNAME` (optional): the name of the author of the messages on Discord. Default: `bucket-backup`
* `SLACK_TOKEN` (optional): token of a Slack incoming webhook, the part after `https://hooks.slack.com/services/` (`T.../B.../...`). Disabled when it's empty (default) or `changeit`

They're independent: with both, each message goes to Discord and to Slack.

For each bucket, there is a message with the address of the bucket when the backup starts, then another one when it's done, with its size and its duration, or when it failed, with the reason. A problem with Discord or Slack is only logged: the backup goes on.

With the ansible role, set `backup_discord_token` (and, optionally, `backup_discord_username`), `backup_slack_token`, or both.

## Commands

The container runs the backup, then the clean step. Two commands run only one of them, and always exit with `1` when it fails:

```shell
docker run --rm --env-file .env -v "$PWD/test:/test" comworkio/bucket-backup:latest          # backup, then clean
docker run --rm --env-file .env -v "$PWD/test:/test" comworkio/bucket-backup:latest backup
docker run --rm --env-file .env comworkio/bucket-backup:latest clean
docker run --rm comworkio/bucket-backup:latest version
```

## Upgrade from 2.x

The variables, the endpoints, the names of the backups and the exit code are the same: only the tag of the image changes. The differences:

* the image doesn't have the MinIO client (`mc`) nor a shell script anymore
* a `DATE_FORMAT` without its `+` works, and an empty `MAX_RETENTION` is the default one. Version 2.x removed all the previous backups in both cases
* with a wrong `MAX_RETENTION`, nothing is removed
* an endpoint of Scaleway or OVH with a `/` at the end works
* the empty objects which some consoles create as folders aren't removed

## Run it

### With docker compose

You can check our [`docker-compose.yml`](./docker-compose.yml)

```shell
cp .env.dist .env
# replace the values
docker compose up --build
```

### Deployment with ansible

You can check our ansible role [here](./ansible-bucket-backup)

You'll find a tutorial on how to use it with ansible on the [comwork cloud documentation](https://doc.cloud.comwork.io/docs/tutorials/dbaas#backup-on-buckets).

## Development

```shell
./ci/lint.sh # golangci-lint
./ci/test.sh # the tests, with a throwaway object storage
```

The version is in the file [`VERSION`](./VERSION): change it to deliver a new image.
