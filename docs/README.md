# Documentation maintenance

**English** | [Italiano](README-it.md)

Start with the [fork guide](fork.md) for the complete extension reference and [upstream documentation](https://gokapi.readthedocs.io/en/stable/) for the shared core. The fork's Markdown pages are maintained in this directory. English is the default; each Italian translation uses the -it.md suffix. See the [Italian index](fork-it.md):

- [Deployment, configuration, migration and backup](fork-deployment.md)
- [Upload defaults, clipboard uploads and file previews](uploads.md)
- [Per-user encryption policies and API](encryption-policy.md)
- [Native TOTP, recovery codes and administrator recovery](totp.md)
- [Native WebAuthn passkeys](passkeys.md)
- [Instance appearance and background images](themes.md)
- [Release automation, tags, development and tests](custom-release-automation.md)

The GitHub Wiki is a separate Git repository. The [Publish fork wiki](../.github/workflows/publish-wiki.yml) workflow validates link conversion, page count, language pairs, preservation of unmanaged content and idempotence on documentation pull requests, then publishes the curated English and Italian guides on master documentation changes and manual dispatch, preserving unrelated existing pages. Its only managed pages are the Fork-* pages listed in the workflow and a delimited navigation block in Home.

If the workflow cannot clone the wiki, initialize it by saving an initial Home page in the GitHub Wiki tab. If the wiki exists but GitHub does not grant the repository workflow token access to it, optionally configure the repository Actions secret WIKI_TOKEN with a credential authorized to write to the wiki. Store the token only as a secret, never in the code. Alternatively, use the following local procedure with your existing authenticated Git client. No credentials should be committed to the repository.

```bash
git clone https://github.com/erathaowl/Gokapi.git
git clone https://github.com/erathaowl/Gokapi.wiki.git
python3 Gokapi/docs/publish_wiki.py Gokapi.wiki
cd Gokapi.wiki
git diff
git add Home.md Fork-*.md
git diff --cached --stat
git commit -m "Update fork documentation"
git push
```

Review any existing wiki-specific instructions before editing or publishing. The generator updates only managed pages and the managed link section in Home. It does not delete other files or force-push. Edit the canonical Markdown documents in the main repo, updating both language versions and preserving setting names, code examples and technical values, so README and wiki can stay aligned.
