# Up Bank Web Interface

A self-hosted web interface for [Up Bank](https://up.com.au/) with 2Up (joint account) contribution tracking tools.

## Features

- View accounts and transactions
- Filter transactions by date, category, status, and direction
- 2Up contribution tracker - see who's contributed what to joint accounts
- Pattern-based contributor classification for external transfers
- Split calculator for dividing expenses

## Setup

1. Get an Up Bank API token from <https://api.up.com.au>
2. Run the server:

```bash
go build -o up .
./up
```

3. Open <http://localhost:8080> and enter your API token

## Configuration

2Up settings (split ratios, contributor mappings) are stored in your browser's localStorage.

## Requirements

- Go 1.21+
- [templ](https://templ.guide/) for template generation

## Development

```bash
# Generate templates
templ generate

# Build and run
go build -o up . && ./up
```
