---
description: Point feature-complete.coles.codes at the GitHub Pages site, get the HTTPS certificate issued, enforce HTTPS and verify the domain, from the web UI or the gh and aws CLIs.
---

# Set Up the Docs Domain

For maintainers. This page serves the docs at
`https://feature-complete.coles.codes/` from GitHub Pages, with HTTPS and a
verified domain. You need admin access to the repo and to the DNS for
`coles.codes`, which is hosted in Route 53. The work takes about ten minutes.
Waiting for DNS and the certificate can add up to an hour.

The site is built and deployed by `.github/workflows/docs.yml` on every push
to `main`. Pull requests only build it, with `--strict`.

Each step gives the web UI route and the CLI route. The CLI commands need
`gh` signed in as a repo admin, and `aws` signed in to the account that holds
the `coles.codes` hosted zone.

**Do the steps in order.** GitHub checks DNS when you set the custom domain.
If the record does not exist yet, it never requests a certificate and does
not try again by itself.

## 1. Set Pages to Deploy From Actions

1. Open the repo's **Settings**, then **Pages**.
2. Under **Build and deployment**, set **Source** to **GitHub Actions**.

Or from the CLI:

```bash
gh api -X POST repos/MattJColes/feature-complete/pages -f build_type=workflow
```

Until this is done, the `docs` workflow builds the site and then fails at the
deploy step with `Failed to create deployment (status: 404)`.

Push to `main`, or run the `docs` workflow by hand, and check the site loads
at `https://mattjcoles.github.io/feature-complete/` before going further.

## 2. Add the DNS Record

At the DNS host for `coles.codes`, add one record:

| Type | Name | Value |
|---|---|---|
| `CNAME` | `feature-complete` | `mattjcoles.github.io` |

Use the account's Pages host, not the repo path. GitHub works out the repo
from the custom domain setting.

In Route 53 from the CLI, find the hosted zone and then add the record. The
TTL of 60 matches lgtmaybe's record.

```bash
ZONE=$(aws route53 list-hosted-zones-by-name --dns-name coles.codes --query 'HostedZones[0].Id' --output text)
```

```bash
aws route53 change-resource-record-sets --hosted-zone-id "$ZONE" --change-batch '{"Changes":[{"Action":"UPSERT","ResourceRecordSet":{"Name":"feature-complete.coles.codes","Type":"CNAME","TTL":60,"ResourceRecords":[{"Value":"mattjcoles.github.io"}]}}]}'
```

If the DNS host proxies traffic, as Cloudflare does by default, turn the proxy
off for this record (DNS only). GitHub cannot issue the HTTPS certificate
through a proxy.

Check the record from a terminal:

```bash
dig +short feature-complete.coles.codes CNAME
```

It should print `mattjcoles.github.io.`. Wait for this before step 4.

## 3. Verify the Domain on the Account

Verifying stops anyone else from claiming a subdomain of `coles.codes` on
GitHub Pages. If `coles.codes` is already verified for lgtmaybe, skip this
step: the verification covers every subdomain.

1. Open your GitHub **Settings** (the account, not the repo), then **Pages**.
2. Choose **Add a domain** and enter `coles.codes`.
3. Add the TXT record GitHub shows to the DNS host, then choose **Verify**.

## 4. Set the Custom Domain

1. Back in the repo's **Settings**, **Pages**, enter `feature-complete.coles.codes` under **Custom domain** and save.
2. Wait for the DNS check to pass. GitHub then requests a certificate.

Or from the CLI:

```bash
gh api -X PUT repos/MattJColes/feature-complete/pages -f cname=feature-complete.coles.codes
```

With an Actions deploy, the custom domain lives in the repo settings. The
`docs/CNAME` file is kept as a record of the domain and for a branch deploy,
but the Actions deploy does not read it.

## 5. Wait for the Certificate

Watch the certificate's state:

```bash
gh api repos/MattJColes/feature-complete/pages --jq '.https_certificate'
```

It moves through `new`, `authorization_pending` and `authorized` to
`approved`. Once it reads `approved` and lists `feature-complete.coles.codes`
under `domains`, the certificate is in. It usually takes a few minutes. GitHub
renews it before it expires.

If it prints `null` a few minutes after the domain is set, GitHub never started.
This happens when the domain was set before the DNS record existed. Remove the
domain and set it again:

```bash
gh api -X PUT repos/MattJColes/feature-complete/pages -F cname=
```

```bash
gh api -X PUT repos/MattJColes/feature-complete/pages -f cname=feature-complete.coles.codes
```

## 6. Enforce HTTPS

Tick **Enforce HTTPS** in **Settings**, **Pages**. Use the web UI for this
step. Setting `https_enforced=true` through the API can report `true` while
the site goes on serving plain `http://` with no redirect. If you used the API
and see no redirect, untick the box in the UI, wait a few seconds and tick it
again.

The CLI command fails with `The certificate does not exist yet` until step 5
reads `approved`.

## Check It Worked

Run these from your own machine:

```bash
curl -sI http://feature-complete.coles.codes/ | head -3
```

This should print `301` with `Location: https://feature-complete.coles.codes/`.

```bash
echo | openssl s_client -connect feature-complete.coles.codes:443 -servername feature-complete.coles.codes 2>/dev/null | openssl x509 -noout -subject -issuer -ext subjectAltName
```

This should list `DNS:feature-complete.coles.codes` and a Let's Encrypt
issuer. A `*.github.io` subject means the certificate is not in yet.

Also check:

- `https://feature-complete.coles.codes/llms.txt` returns the plain-text index.
- **Settings**, **Pages** shows the domain as verified, with no DNS warning.

GitHub's CDN caches pages for up to ten minutes (`Cache-Control: max-age=600`).
A check soon after a change can show the old answer. The `X-Cache` and `Age`
headers show whether you got a cached copy. A query string does not get
around the cache.

## If It Goes Wrong

- **Deploy fails with `Failed to create deployment (status: 404)`**: Pages is not turned on. Do step 1, then rerun the `docs` workflow.
- **404 at the custom domain**: the Pages source is not **GitHub Actions**, or the last `docs` run failed. Check the workflow run.
- **"Domain's DNS record could not be retrieved"**: the record has not spread yet, or the proxy is on. Check with `dig` and wait.
- **`https_certificate` stays `null`**: the domain was set before DNS resolved. Remove and re-add it, as in step 5.
- **`The certificate does not exist yet`**: the certificate is still being issued. Wait for step 5 to read `approved`.
- **`https_enforced` is `true` but `http://` returns `200`**: toggle **Enforce HTTPS** off and on in the web UI, as in step 6.
