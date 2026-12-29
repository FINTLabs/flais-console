#!/usr/bin/env sh
#MISE description="Validate embedded Cedar policies against the schema"
set -eu

dir=internal/auth/authz
validate() {
    cedar validate --validation-mode strict --schema "$dir/schema.cedarschema" --policies "$1"
}

validate "$dir/policies/console.cedar"

# Guard against inadvertently dropping strict attribute validation.
fixture=$(mktemp)
trap 'rm -f "$fixture"' EXIT
sed 's/principal.isAdmin/principal.unknownAttribute/' "$dir/policies/console.cedar" > "$fixture"
if validate "$fixture" >/dev/null 2>&1; then
    echo "Cedar accepted an undeclared attribute" >&2
    exit 1
fi
