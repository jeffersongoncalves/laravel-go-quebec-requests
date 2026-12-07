![Laravel Go Quebec Requests](banners/laravel-go-quebec-requests.png)

# Laravel Go Quebec Requests

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-quebec-requests?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-quebec-requests/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-quebec-requests/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-quebec-requests/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-quebec-requests?style=flat-square)](LICENSE.md)

Quebec Law 25 privacy requests (ss. 27 to 34) for [Laravel for Go](https://go.laravel.com): open a request, verify the requester, fulfil access and portability (a JSON export on a disk, s. 27) or deletion (the anonymization of [laravel-go-privacy](https://github.com/jeffersongoncalves/laravel-go-privacy), s. 28) on its own, answer the other rights by hand, track the 30-day deadline (an unanswered request is deemed refused, s. 32) and list overdue requests (`quebec:requests-overdue`). Models are declared on [laravel-go-quebec](https://github.com/jeffersongoncalves/laravel-go-quebec).

Go port of [jeffersongoncalves/laravel-quebec-requests](https://github.com/jeffersongoncalves/laravel-quebec-requests).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-quebec-requests
```

```go
import (
	"github.com/jeffersongoncalves/laravel-go-privacy"
	"github.com/jeffersongoncalves/laravel-go-quebec"
	"github.com/jeffersongoncalves/laravel-go-quebec-requests"
)

laravel.Options{
	Packages: []laravel.Package{
		quebec.New(func(cfg *privacy.Config) {
			cfg.Models = []privacy.Model{
				{Name: "User", Table: "users", Fields: []privacy.Field{{Column: "email", Anonymize: privacy.Mask}}},
				{Name: "Order", Table: "orders", Fields: []privacy.Field{{Column: "address"}}},
			}
		}),
		quebecrequests.New(func(cfg *quebecrequests.Config) {
			// orders.user_id points at the person: their orders are theirs too
			cfg.Related = []quebecrequests.Related{{Model: "Order", Column: "user_id"}}
		}),
	},
}
```

| Env | Default | |
|---|---|---|
| `QUEBEC_REQUESTS_DEADLINE_DAYS` | `30` | Days to answer in writing (s. 32) |
| `QUEBEC_REQUESTS_EXTENSION_DAYS` | unset | The private sector act has no extension: `Extend` refuses unless you set one |
| `QUEBEC_REQUESTS_DISK` | default disk | Disk of the exports |
| `QUEBEC_REQUESTS_DIRECTORY` | `quebec/requests` | Directory of the exports |

The `quebec_requests` migration is registered by the package.

## Usage

Types: `Access`, `Portability` (s. 27), `Rectification`, `Deletion` (s. 28), `Deindexation` (s. 28.1), `AutomatedDecision` (s. 12.1).

```go
requests := quebecrequests.From(r)
ana := privacy.NewSubject("User", user.ID)

req, err := requests.Open(r, quebecrequests.Access, nil, quebecrequests.Requester{Email: "ana@example.com"})
requests.Verify(r, &req, &ana)                 // identity checked, person attached
requests.Fulfil(r, &req, "Sent by email")      // export to quebec/requests/request-1.json, completed

requests.Fulfil(r, &deletion, "")              // deletion: anonymize every record
requests.Complete(r, &deindex, "Link de-indexed.")        // rights answered by hand
requests.Reject(r, &rectification, "Identity not confirmed") // give the reasons and the remedy (s. 34)
requests.Extend(r, &req, "Large export")       // once, only with QUEBEC_REQUESTS_EXTENSION_DAYS

requests.Export(r, ana)                        // {"User": [{..}], "Order": [{..}, {..}]}
quebecrequests.Overdue(r)                      // open requests past due: deemed refused
```

```bash
your-app quebec:requests-overdue
```

Every function returns an `error` (closed, unverified or by-hand request, no person, no extension configured, already extended or overdue on `Extend`, unknown model, query and disk errors). Differences from the PHP package: no events (check `Overdue` from your own schedule), and a person's records are their own privacy model plus `Related` ones instead of a `ResolvesPerson` contract.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
