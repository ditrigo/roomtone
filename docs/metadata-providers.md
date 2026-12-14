# External metadata providers

Roomtone can use one configured metadata service at a time. The service runs as a separate HTTP process and can be implemented in any language. Roomtone works with local tags, manual corrections and artwork with no provider configured.

## Connect a provider

Start the provider on a network reachable by the Roomtone server. For Docker Compose, attach a provider container to the `app` network with an override file. Add a separate egress network to the provider only if it needs upstream access. Avoid publishing the provider's port on the host. For a service on another host, use HTTPS and restrict network access to Roomtone.

```dotenv
ROOMTONE_METADATA_URL=http://metadata-provider:8081
ROOMTONE_METADATA_ID=my-provider
ROOMTONE_METADATA_IMAGE_ORIGINS=https://covers.example.org
ROOMTONE_METADATA_DISCOVERY=false
```

Recreate the Roomtone container after changing the configuration. The ID is a stable lowercase identifier, used to distinguish saved records and artist credits from different providers. Image origins are an optional space-separated HTTPS allowlist for browsers. Enable discovery only if the service implements both recommendation routes. Roomtone shows metadata search and bulk operations to administrators, and discovery to listeners when configured.

Remove `ROOMTONE_METADATA_URL` and recreate Roomtone to disconnect the service. Saved metadata remains visible, and administrators can remove it. Switching to another provider retains existing edits and uses the new provider for new lookups. Bulk jobs skip records already populated. Reconnect with the same ID to reuse saved associations.

## Implement the contract

The [OpenAPI contract](../contracts/metadata-provider.openapi.yaml) defines the HTTP API. Implement search and record lookup first. ISRC, album tracks and recommendations are optional. The provider receives only the parameters in the contract. It does not get a mount for the library or database, receive Roomtone authentication headers, or run inside the Roomtone process. It should use its own upstream credentials where the source requires them.

- Return `200` with a JSON object or array and use `[]` for an empty result. Return `404` for records that cannot be found, `404` or `501` for unsupported optional operations and `429` for throttling.
- Return a stable record `id`, `resource` (`track`, `album` or `artist`) and `title`. Album track lists return `track` records. Top tracks and related artists return their corresponding resource types.
- Provider IDs in incoming responses are replaced with the one configured by the administrator. Provide `sourceUrl` if an HTTPS link to the original record is available. `imageUrl` is accepted only from configured origins.
- Keep responses at or below 500 entries and 2 MiB. Requests time out after 10 seconds. Redirects are rejected. The core applies matching, permissions, persistence and existing-edit precedence.

Saved matches can become part of Roomtone's database and backups. Choose upstream metadata whose terms permit your intended use, including local storage when using save or bulk-fill features.

## Try a local example

The [Python example](../examples/metadata-provider/server.py) serves a synthetic artist, album and two tracks. It needs no upstream account. From a source checkout with Roomtone running, use the same project and environment as the main stack.

```sh
python3 examples/metadata-provider/test_provider.py
docker compose -f compose.yaml -f examples/metadata-provider/compose.yaml up -d --wait metadata-provider roomtone
```

As an administrator, search the metadata for “Night Platform” by “Mara Vale”. The result should belong to the example provider. Searching for “Absent” returns no matches. To return to the original configuration run both commands below. The first removes only the example container.

```sh
docker compose -f compose.yaml -f examples/metadata-provider/compose.yaml rm -sf metadata-provider
docker compose up -d --wait roomtone
```

Run `go test ./internal/api -run Metadata` from apps/backend to check how Roomtone handles unavailable providers, timeouts and disabled integration.
