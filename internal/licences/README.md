# licences

The third-party packages bp ships, with the texts of their licenses, and the rules that merge and filter them with those the server ships.

The list is embedded in bp by `licences.gen.go`, which [`cmd/licences`](../../cmd/licences/README.md) writes (`make licences-generate`, run by `make generate`, `make install`, `make go-build` and GoReleaser). Like any generated file, it is never edited nor committed. Without it, bp still compiles, and `All` returns `ErrNotGenerated`: the generator lists what bp imports, this package included, before the file exists.

## Usage

```go
own, err := licences.All()
list := licences.Merge(
	licences.List{Origin: licences.CLI, Licences: own},
	licences.List{Origin: licences.Server, Licences: served},
)
found := licences.Filter{Origins: []licences.Origin{licences.CLI}, Query: "mit"}.Apply(list)
```

| Function / type     | Does                                                                                                                                                                             |
|---------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| `Licence`           | A package: name, version, SPDX license, source, modification and text, with the JSON names of the server's `GET /licences`                                                       |
| `All`               | The packages bp ships, sorted; decoded at each call                                                                                                                              |
| `ErrNotGenerated`   | Returned by `All` when bp was built without the list                                                                                                                             |
| `Sort`              | Sorts by name, whatever its case, then by version                                                                                                                                |
| `Encode`, `Decode`  | The form embedded: JSON, compressed, in base64                                                                                                                                   |
| `Merge`, `List`     | One list of those of each origin, sorted by name; a package several ship is there once when its name, version (`v1.0.0` is `1.0.0`), license, modification and text are the same |
| `Listed`, `Origin`  | A package of a merged list, and what ships it: `cli`, `server`                                                                                                                   |
| `IDs`               | The licenses of an SPDX expression: `MIT AND ISC` has two                                                                                                                        |
| `CountIDs`, `Count` | The licenses of a list, and how many packages have each                                                                                                                          |
| `Filter`            | Keeps the packages by origin, license (one is enough), name, and text searched in the name or the license                                                                        |

The web app's Licenses page merges and filters by the same rules: change both together.

## Dependencies

None: standard library only.
