# report.jq prints what the check of the deps monitor found, for the monitor's agent, then the verdict kiln reads. Its
# input is an object for each go.mod the check read: its file, its updates and its deprecated modules, as lib/updates
# and lib/deprecated print them, and the object lib/settled prints. $asks holds the check's other asks, a line each.
#
# lib/named reads each version to require from the text. A version is printed with the day it was released. Its age would
# change what the check found each day.

def rows: split("\n") | map(select(. != ""));
def on: if . then ", released \(.)" else "" end;

def updates: .updates | rows | map(split(" "));
def section:
  (updates | map("  update \(.[0]) \(.[1]) => \(.[2])\(.[3] | on)" + if .[4] == "-" then "" else ", raises go to \(.[4])" end))
  + (.require | map("  require \(.module) \(.take)\(.day | on)"))
  + (.fixed | map("  \(.id) in \(.module) \(.at // ""), fixed in \(.fixed): \(.summary)"));

. as $files
| (map(updates | length) | add) as $count
| (map(.require[]) | length) as $raised
| (map(.deprecated | rows[]) | unique) as $deprecated
| (map(.fixed[] | "\(.id) in \(.module)") | unique) as $fixed
| ([map(.unfixed[]
        | if .module == "stdlib" or .module == "toolchain" then "\(.id) in \(.module): only a newer Go can fix it"
          else "\(.id) in \(.module): go.mod can require no version that fixes it" end) | unique[]]
   + ($asks | rows)) as $ask
| (if $count + $raised == 0 then empty else
    "The monitor's command requires each version below, then tidies the go.mod that holds it. An update is the newest",
    "release at least 7 days old. The code calls a function with each vulnerability below.",
    ($files[] | section as $lines | select($lines != []) | "", "\(.file):", $lines[]),
    "" end),
  (if $deprecated == [] then empty else
    "Each module below is deprecated. The developer chooses its replacement, so the fix keeps it:", "",
    ($deprecated[] | "  " + sub(" "; ": ")),
    "" end),
  ({fix: ($count + $raised > 0),
    summary: ([
      (if $fixed == [] then empty else "fixes " + ($fixed | join(", ")) end),
      "\(if $count == 0 then "no" else $count end) update\(if $count > 1 then "s" else "" end) at least 7 days old in "
        + (map(.file) | join(", ")),
      ($deprecated[] | sub(" "; " is deprecated: "))] | join("; "))}
   + (if any($files[].require[]; .young) then {mustAccept: true} else {} end)
   + (if $ask == [] then {} else {ask: $ask} end)
   | tojson)
