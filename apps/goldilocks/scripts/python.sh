#!/bin/sh
# Run the first Python 3 found, the same order the scraper runner uses.
if [ -n "$COGS_PYTHON" ]; then exec "$COGS_PYTHON" "$@"; fi
for p in python3 python3.13 python3.12 python3.11 python3.10; do
	if command -v "$p" >/dev/null 2>&1; then exec "$p" "$@"; fi
done
echo "python.sh: no python3 on PATH (install it or set COGS_PYTHON)" >&2
exit 127
