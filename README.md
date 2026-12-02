# Stepolonia

Stepolonia is a Go and Nuxt portal platform. Installations share code and have separate PostgreSQL databases, settings, and content.

The project is in pre-release development. Public content and site settings are available through a read-only API and Nuxt SSR. Private administration provides sign-in and access-controlled editing over HTTPS with explicit configuration. The portal title and interface messages come from the site publication.

## Repository layout

| Path | Contents |
|---|---|
| `apps/api/` | Go API and database tools |
| `apps/web/` | Nuxt frontend |
| `packages/sdk/` | OpenAPI, generated TypeScript types, and Fetch client |
| `infrastructure/` | Docker Compose, Caddy, and PostgreSQL |
| `scripts/` | Installation and verification tools |
| `sites/example.test/` | Example installation configuration |

## Local development

Swagger UI is served by the Go API at `/docs` when `API_DOCS_ENABLED=true`. It sends requests to the selected installation and reads its published content. The public OpenAPI document is at `/openapi.json`. The default Caddy configuration keeps the documentation routes private.

To inspect a running local installation, start a temporary API process on loopback using the installation's existing database and runtime account. Substitute the site's identifier for `example.test`:

```sh
python3 scripts/site_config.py --site example.test run --rm --no-deps -e API_DOCS_ENABLED=true -p 127.0.0.1:8081:8080 api
```

Open [Swagger UI](http://127.0.0.1:8081/docs). Ctrl-C stops this process.

When a local installation enables both documentation and administration, Swagger starts in **All operations** and serves the combined document at `/docs/openapi.json`. The selector also opens the public and administration contracts individually. Huma generates the public document from handler registrations. The administration document uses the same Go route registry as HTTP mounting. Language directory schemas are derived from the Go request and response types. The SDK consumes the public document.

### Full installation

Install Docker with Compose and BuildKit, Make, and the CPython version in `.python-version`. The initial build needs network access. Go and Node.js are installed in the builder containers. If you use pyenv, run `pyenv install -s "$(cat .python-version)"` to install the pinned Python version.

```sh
make python-version-check
make up
```

The default installation is `example.test`, served on [http://127.0.0.1:8080](http://127.0.0.1:8080). A new installation returns 503 until the operator applies the schema and publishes the first site settings revision. Initialize the selected installation with its own title and initial language.

```sh
make SITE=example.test migrate
python3 scripts/db_tools.py --site example.test initialize-site "Polacy w Kazachstanie" pl
```

The command publishes the initial PostgreSQL interface catalogs for `en`, `kk`, `pl` and `ru` once. Later edits are available in Administration at `/admin` for an account with `settings.manage`. Saving a draft preserves the public revision until publication. Run `make SITE=example.test smoke` after the initial publication. The example installation serves local HTTP.

Administration requires the configured HTTPS origin. For a different installation:

```sh
python3 scripts/setup-local.py --site another.test --port 8081
make SITE=another.test up
```

Local configuration is stored in `sites/<SITE>/.env`, and passwords in `sites/<SITE>/.secrets/`. Git ignores these files. Setup preserves existing values and verifies ownership, file type, and the absence of links before changing secret permissions through open file descriptors. An existing database's credentials and volume require their own change procedure.

Administration requires a canonical HTTPS origin. Set `ADMIN_AUTH_ENABLED=true`, `ADMIN_AUTH_ORIGIN`, `ADMIN_DB_USER` and `ADMIN_DB_PASSWORD_FILE` in the API process. Configure `ADMIN_AUTH_PROXY_CIDRS` only for trusted proxies. Portal settings and content edits use a distinct verified login through `CONTENT_EDITOR_DB_USER` and `CONTENT_EDITOR_DB_PASSWORD_FILE`.

On a freshly migrated installation, run `bootstrap-admin` with the database tools, the selected `SITE` and an interactive terminal. Confirm the target database and enter the first administrator's login and password. The bootstrap is one-time. Subsequent users can sign in with the credentials created in **Access → Users**, and an administrator grants roles separately. Sensitive access and account commands can ask the signed-in user to re-enter their password.

To set a local default installation, use the ignored `.site.mk`:

```make
SITE ?= another.test
```

### Public content

`/{lang}/articles` lists published articles, and `/{lang}/articles/{slug}` opens a published article. The homepage chooses the language from the visitor's saved choice, `Accept-Language`, or the published content default, in that order. A localized URL selects content directly. Article language switches link to published translations.

`GET /api/v1/site` returns settings and visitor UI text from the same published PostgreSQL revision. If the requested catalog is missing, the API uses the installation's published fallback. Missing publication or invalid language configuration returns 503. Compose sets `NUXT_API_ORIGIN` for SSR. Set it explicitly when starting Nuxt separately. Browser requests use the current site's origin. Set `NUXT_PUBLIC_SITE_ORIGIN` to a trusted public HTTPS origin to enable canonical links. Responses carry `noindex, nofollow`. The published revision controls settings and UI text without a frontend rebuild.

The administration page reads `GET /api/v1/admin/ui/entry` without credentials for sign-in text. After a full session is established, `GET /api/v1/admin/ui/catalog` supplies the workspace catalog. Slug suggestions require an active authoring, content type administration or settings grant. Both read the same published settings and appear in the administration and combined OpenAPI documents.

Markdown renders through the allowed Vue nodes. Images currently render as alternative text.

The PostgreSQL, API, Nuxt, and Caddy runtime images use non-root users and omit a shell. Caddy publishes the only host port in the standard Compose installation.

## Database and languages

Run migrations separately from the API and pass the target `SITE` explicitly. Use a new installation or one approved for database maintenance.

```sh
python3 scripts/setup-local.py --site sandbox.test
python3 scripts/site_config.py --site sandbox.test up -d --wait postgres
make SITE=sandbox.test migrate
make SITE=sandbox.test migrate ACTION=status
```

The one-shot `db-tools` container uses the target database's owner secret. The runtime login can read approved public views. It has no DDL access. The domain Goose migrations define the PostgreSQL 18 schema. Before schema creation and on repeated `up`, the tooling rejects inconsistent runtime privileges and schema drift, including public-view filters, constraints, and guard function bodies. Inspect `ACTION=status`, fix the cause, and retry `migrate up` after a failure. Before MVP, edit the domain migration that owns the definition.

In **Structure → Collections**, open a collection and choose **Collection settings → Name and translations** to edit its base name and translations. Structure, content navigation, relation targets and access rules use the name for the interface language. An omitted translation uses the base name, or the built-in label when the base name is empty. Renaming preserves the collection key, routes, materials and grants.

To designate a homepage introduction, create a collection through the Registry API with key `portal_home` and namespace `collection-portal-home`. Use the standard title and slug fields and add a required public localized Markdown field named `body`. Create a draft in that collection and run `python3 scripts/db_tools.py --site example.test bind-portal-home ITEM_ID` as the installation's database operator. Editors open the bound draft from its collection, translate it, and publish it through the regular editorial workflow. The binding survives changes to the draft's slugs.

To let editors arrange the homepage sections, add `home_sections_order` as an optional public localized enum with codes `events_first` and `articles_first`. Provide a display label for each editorial language and grant editors access to the new field. For an existing homepage, adopt the new schema and review all currently published translations before the first publication on that schema. After that, publishing a translation updates its section order. Events appear first when no order is published.

To enable homepage pins, add each section's four optional public localized fields in one Registry command. Use `home_articles_mode` and `home_events_mode` as enums with codes `latest` and `manual`. Use `home_article_1` through `home_article_3` as relations to Article and `home_event_1` through `home_event_3` as relations to Event. Set localized field labels that identify the section and position, then grant editors read and update access to all four fields in the section. The editor saves them as a group. A new selection requires a readable published target in the same language. Publishing the homepage places visible pins first, in their saved order. The public collection order fills remaining places in that language: newest first when dates are public, otherwise stable item order. Unpinning a material returns it to its ordinary position in the collection.

Add optional public localized integer fields `home_articles_count` and `home_events_count` with `min: "1"` and `max: "12"` to configure each section’s card count. Give the counts distinct labels such as “Number of article cards” and “Number of event cards” in each editorial language. Grant editors read and update access, then adopt the revised schema for the homepage draft. Sections default to three cards until a count is published. When the count is smaller than the number of visible pins, the homepage displays the leading pins and keeps the others in the draft and publication.

`ACTION=down` removes the application schema and its data. It requires `DISPOSABLE=1` and the test harness's ownership marker. The project, database, volume, `stage12_` database prefix, and database metadata token must agree. Recover persistent data from a separately managed backup.

Migrations install `en`, `ru`, `pl` and `kk` as disabled language entries. Import preserves the enabled state of existing languages. Initialization enables the starter catalogs together with the first publication.

The importer accepts UTF-8 CSV up to 8 MiB with this exact header:

```csv
code,name,native_name,direction
pl,Polish,Polski,ltr
```

```sh
make SITE=sandbox.test import-languages FILE=/absolute/path/languages.csv
```

Normalized BCP 47 codes are stored in lowercase and have a length of 2–63 bytes. Both names must be 1–200 characters after trimming and may not contain control characters. Invalid files are rejected atomically. Repeated import updates metadata while preserving availability and translations.

Administration provides JSON exchange for the language directory. Requests use the installation’s canonical HTTPS origin and a full session with `settings.manage`. Writes also require `X-CSRF-Token` and a recent password check.

- `GET /api/v1/admin/settings/languages` lists enabled and disabled entries. Add `?code=pl` to filter.
- `GET /api/v1/admin/settings/languages/definition?code=pl` exports a single editable JSON document.
- `POST /api/v1/admin/settings/languages` imports that document. Keep the exported `expected_version` to edit the same code. Omit it and choose a new code to create a disabled entry. Correct any overlong names or control characters found in older CSV records before importing them.
- `POST /api/v1/admin/settings/languages/availability` accepts `code`, `expected_version` and `enabled`. To disable a language, first remove references from active settings and published content.

An enabled language appears in the interface menu after its complete UI catalog has been published. This takes effect without rebuilding the portal.

The bootstrap container initializes the Alpine/musl PostgreSQL 18.7 cluster. The runtime uses UID/GID 999 and `/var/lib/postgresql/18/docker`. Validate locale and collation and use dump/restore before moving a cluster from Debian/glibc. The image includes PL/pgSQL, ICU, XML, LDAP, LLVM JIT and contrib, and uses SCRAM-SHA-256 for authentication. Kerberos/GSS, PL/Perl, PL/Python and PL/Tcl are excluded.

## Checks

| Command | Checks |
|---|---|
| `make setup` / `make config` | Create missing local configuration and secrets / run setup and silently validate Compose |
| `make up` | Prepare missing local configuration, build images and start the selected installation |
| `make down` | Stop and remove its containers and network. Keep its database volume |
| `make build` | Build images |
| `make lint` / `make duplicates` | Static checks / duplication scan |
| `make sdk` / `make sdk-check` | Regenerate / verify OpenAPI and TypeScript |
| `make test` | Source, Dockerfile, and unit checks. Separate targets below exercise PostgreSQL and Chromium. |
| `make db-test` | Disposable PostgreSQL schema, roles, and CLI |
| `make publishing-test` | Live publishing, API, SSR, and Chromium |
| `make auth-test` | PostgreSQL identity, HTTPS, and browser security |
| `make smoke` / `make e2e` | The same HTTP, container and networking checks against the running installation |
| `make lifecycle` | Run smoke checks, stop and restart PostgreSQL, then stop and recreate the selected stack and verify persistence |
| `make isolation` | Separate installation and PostgreSQL dump/restore |
| `make resource-test` | Single-installation resource measurements |
| `make image-audit` | Run lint, build the images, then scan them with Grype for High or Critical findings |
| `make verify` | Run lint, config, tests, builds, database and browser checks, and the image audit. Smoke, lifecycle, isolation and resource checks run separately |

Pass `SITE=...` to select an installation. `make lifecycle` temporarily stops the selected stack. `make isolation` cleans up the resources it creates. Docker Compose `down --volumes` deletes managed volumes and their data.

The database tests require host Go and a C compiler for race detection. They create their own installation, expose PostgreSQL on a random loopback port, and clean up their resources afterward. Their passwords are read from files. SDK generation and checks require Go from `apps/api/go.mod`, Node.js 26.13.1, and npm 11.21.3 on the host.

`make resource-test` requires Docker with CPU 0, Go, Node.js and Chromium. Run `npm ci --ignore-scripts` and `node node_modules/playwright/cli.js install chromium` in `apps/web` first. The harness exercises a synthetic installation with keep-alive connections, a shared CPU, and a combined 1216 MiB container memory limit without swap. To set the duration and concurrency, run `python3 scripts/test-resources.py --seconds 60 --concurrency 4`. Build and load generation run outside the measured containers. The `docker stats` samples describe container usage at sampling times.

Install SQLFluff 4.5.0 into a separate environment before running `make lint-sql` or the local lint and Verify targets.
The SQL check also reports file size and top-level statements and objects for every migration. The portal settings schema and its starter data have separate migrations.

```sh
make python-version-check
python3 -m venv /tmp/stepolonia-sqlfluff
. /tmp/stepolonia-sqlfluff/bin/activate
python3 -m pip install -r infrastructure/quality/sql-requirements.txt
make lint-sql
```

The [PR CI Watch workflow](.github/workflows/ci-watch.yml) watches the configured checks on its GitHub schedule and reports failures and long waits. [PR Merge Notice](.github/workflows/ci-merge-notice.yml) posts the result of a squash merge. If GitHub denies comment access, the workflow writes the result to its job summary. Both workflows run on GitHub Actions without external model credentials.

Logs go to the ignored `reports/` directory. See the [quality pipeline](infrastructure/quality/README.md) for tool versions, scan scope, and CI behavior. See the [SDK guide](packages/sdk/README.md) for code generation and client behavior.
