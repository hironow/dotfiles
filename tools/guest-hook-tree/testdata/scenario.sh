#!/bin/sh
set -eu
cd /tmp
name='^TestExecMachineLeavesNoDescendant$/^deadline$/^combined=false$'
./subject -test.run="$name" -test.v -test.timeout=20s > result || { cat result; exit 1; }
# A renamed or skipped subtest also exits successfully without exercising Linux.
grep -F -- '--- PASS: TestExecMachineLeavesNoDescendant/deadline/combined=false (' result
