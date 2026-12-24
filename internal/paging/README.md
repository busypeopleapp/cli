# paging

Fetches the API's lists page by page, for the list commands' `--limit` and `--all`. The server pages lists with the `Range` header (`items=0-99`, at most 100 items) and answers 206 with `Content-Range` (`items=0-99/250`), or 200 with the whole list and no `Content-Range` when everything fits. The generated client then fills `JSON206` or `JSON200`: read the list with `paging.Body(res.JSON200, res.JSON206)`, never `res.JSON200` alone.

## Usage

```go
err := paging.Fetch(ctx, opts.Options, func(ctx context.Context, rangeHeader string) (paging.Page[api.Task], error) {
	res, err := client.ListTasksWithResponse(ctx, project, &api.ListTasksParams{Range: new(rangeHeader)})
	// ...
	return paging.Page[api.Task]{Items: paging.Body(res.JSON200, res.JSON206).List, ContentRange: res.HTTPResponse.Header.Get("Content-Range")}, nil
}, func(task api.Task) error {
	return w.Add(task, ...)
})
```

`Fetch` asks for pages of `MaxPageSize` items (fewer for the last page of a `--limit`), and hands each item to its callback as soon as its page arrives, so that `--jsonl` and the tables print while the next page loads. It stops at `Limit` items, at the last page with `All`, or when the context ends.

| Function / type     | Does                                                                                                                           |
|---------------------|--------------------------------------------------------------------------------------------------------------------------------|
| `Fetch`             | Every page a list command wants                                                                                                |
| `Options`           | `Limit` and `All`, from `app.ListOptionsOf`                                                                                    |
| `Page`              | One answer: its items and its `Content-Range`                                                                                  |
| `Range`             | The `Range` header of `count` items from `start`                                                                               |
| `ParseContentRange` | A `Content-Range` header                                                                                                       |
| `Body`              | The answer of a list route, 200 or 206; an empty one without either                                                            |
| `Raw`               | The answer of a list route whose 206 the API spec does not declare: the generated client leaves the body raw, `Raw` decodes it |

## Dependencies

None.
