# Research sources

> The scope rule: [the STE lint package](../../architecture/packages/internal-stelint.md). The house rules: [ASD-STE100 house rules](../../conventions/ste100-writing.md).

This folder holds the raw research reports and their notes, byte for byte. Each copy is evidence: it shows what a research run found, in its own words. Do not edit a copy in a sub-folder of this folder. The authored files here are this README and the manifest `README.md` of a source folder.

## Layout

Each source has one folder, `<yyyy-mm-dd>-<slug>/`.

| Path | What it holds |
|---|---|
| `report.md` | the report of the research run, when the run wrote a report |
| `notes/<name>` | each notes file of the run, with its name in lower case and with hyphens |
| `README.md` | the manifest, when a source has one: each file, its origin path and its capture time. Write it in STE. The lint does not check it, because it is in a source folder. |

A link inside a source keeps its original target. Thus some links of a source do not resolve from this folder. To read such a target, use the dossier of the source.

The date is the file time of the report. When a source has no report, the date is the file time of its notes folder. The slug is the title of the source in lower case, with hyphens. A sub-folder of the notes keeps its place under `notes/`, with its name in the same form.

## The STE lint does not check the source folders

The STE lint leaves out each path under a sub-folder of `docs/research/sources/` (`InDocsScope` in `go/internal/stelint/stelint.go`). An STE rewrite changes the words of a source, and then the copy is not evidence. The operator approved this exemption on 2026-12-02. The exemption is for the source folders only. This README is not in a source folder, so the lint checks it.

## The dossier carries the facts

Each source must have a research dossier under `docs/research/`, named `<topic>-<yyyy-mm>.md`. The dossier is in STE, and the lint checks it. It gives the facts of the source, and it cites the files of this folder. Read the dossier first. Read a source here to check a claim of the dossier.

## Add a source

1. Make the folder `<yyyy-mm-dd>-<slug>/` for the source.
2. Copy the report to `report.md`, and each notes file to `notes/`.
3. Compare each copy with its original through `cmp`. A difference is an error.
4. Write the manifest `README.md` of the folder, if the source has one. It is recommended when the files have more than one origin.
5. Write the research dossier of the source through the [docs-write skill](../../../skills/docs-write/SKILL.md).
