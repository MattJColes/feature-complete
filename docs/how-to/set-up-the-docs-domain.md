---
description: Point feature-complete.coles.codes at the GitHub Pages site, turn on HTTPS, verify the domain, and set up the GoatCounter analytics site.
---

# Set Up the Docs Domain

For maintainers. This page serves the docs at
`https://feature-complete.coles.codes/` from GitHub Pages, with HTTPS and a
verified domain. You need admin access to the repo and to the DNS for
`coles.codes`. It takes about ten minutes, plus however long DNS takes to
spread.

The site is built and deployed by `.github/workflows/docs.yml` on every push
to `main`. Pull requests only build it, with `--strict`.

## 1. Set Pages to Deploy From Actions

1. Open the repo's **Settings**, then **Pages**.
2. Under **Build and deployment**, set **Source** to **GitHub Actions**.

Push to `main`, or run the `docs` workflow by hand, and check the site loads
at `https://mattjcoles.github.io/feature-complete/` before going further.

## 2. Add the DNS Record

At the DNS host for `coles.codes`, add one record:

| Type | Name | Value |
|---|---|---|
| `CNAME` | `feature-complete` | `mattjcoles.github.io` |

Use the account's Pages host, not the repo path. GitHub works out the repo
from the custom domain setting.

If the DNS host proxies traffic, as Cloudflare does by default, turn the proxy
off for this record (DNS only). GitHub cannot issue the HTTPS certificate
through a proxy.

Check the record from a terminal:

```bash
dig +short feature-complete.coles.codes CNAME
```

It should print `mattjcoles.github.io.`.

## 3. Verify the Domain on the Account

Verifying stops anyone else from claiming a subdomain of `coles.codes` on
GitHub Pages. If `coles.codes` is already verified for lgtmaybe, skip this
step: the verification covers every subdomain.

1. Open your GitHub **Settings** (the account, not the repo), then **Pages**.
2. Choose **Add a domain** and enter `coles.codes`.
3. Add the TXT record GitHub shows to the DNS host, then choose **Verify**.

## 4. Set the Custom Domain

1. Back in the repo's **Settings**, **Pages**, enter `feature-complete.coles.codes` under **Custom domain** and save.
2. Wait for the DNS check to pass. GitHub then requests a certificate, which can take up to an hour.
3. Tick **Enforce HTTPS** once it is offered.

With an Actions deploy, the custom domain lives in the repo settings. The
`docs/CNAME` file is kept as a record of the domain and for a branch deploy,
but the Actions deploy does not read it.

## 5. Set Up Analytics

The site counts page views with [GoatCounter](https://www.goatcounter.com/),
which sets no cookies and stores no personal data. The site code is open
question 9 in [Open questions](../decisions/open-questions.md). The default
is a separate site, so lgtmaybe's numbers stay apart.

1. Sign in to GoatCounter and add a site with the code `feature-complete`.
2. Under the site's settings, add `feature-complete.coles.codes` to the allowed domains.

`docs/javascripts/goatcounter.js` already points at
`https://feature-complete.goatcounter.com/count`. If you choose a shared site
instead, change the endpoint there and close the open question.

## Check It Worked

- `https://feature-complete.coles.codes/` loads with a padlock, and `http://` redirects to `https://`.
- `https://feature-complete.coles.codes/llms.txt` returns the plain-text index.
- A page view appears in GoatCounter within a few minutes.
- **Settings**, **Pages** shows the domain as verified, with no DNS warning.

## If It Goes Wrong

- **"Domain's DNS record could not be retrieved"**: the record has not spread yet, or the proxy is on. Check with `dig` and wait.
- **No Enforce HTTPS option**: the certificate is still being issued. Remove and re-add the custom domain if it has been more than a day.
- **404 at the custom domain**: the Pages source is not **GitHub Actions**, or the last `docs` run failed. Check the workflow run.
