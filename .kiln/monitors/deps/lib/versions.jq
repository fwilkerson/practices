# versions.jq orders Go's module versions and Go's own versions, for each script that compares two.

# key is a module version, such as v1.2.3 or a pseudo-version, as a value jq sorts as go does. A pre-release sorts
# before the release of its numbers. A number in a pre-release sorts by its value, before any word.
def key:
  sub("^v"; "") | sub("\\+.*"; "") | capture("^(?<numbers>[0-9.]+)(-(?<early>.*))?$")
  | [(.numbers | split(".") | map(tonumber)), .early == null,
     ((.early // "") | split(".") | map(if test("^[0-9]+$") then tonumber else . end))];

# major is a version's major version. Go gives v0 and v1 one path, so both are 1.
def major: key[0][0] | if . == 0 then 1 else . end;

# gokey is a version of Go, such as go1.27.4, 1.28rc1 or devel go1.28-abc, as a value jq sorts as go does. "-" is no
# version, and sorts first.
def gokey:
  (capture("(?<a>[0-9]+)\\.(?<b>[0-9]+)(\\.(?<c>[0-9]+))?(?<early>[a-z]+[0-9]*)?") // null)
  | if . == null then [] else [(.a | tonumber), (.b | tonumber), (.c // "0" | tonumber), .early == null, .early] end;
