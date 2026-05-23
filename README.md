# flakehunt

Run your test suite N times and find out which tests are flaky, any language, locally, before you push.

flakehunt runs your test command repeatedly, reads the JUnit XML it emits each run, and reports every test that sometimes passes and sometimes fails, ranked by how unpredictable it is. It works with anything that can write JUnit XML: pytest, jest, go test (via gotestsum), JUnit, rspec, and most other frameworks.

## Install

    go install github.com/septcoco/flakehunt@latest

Or grab a binary from the releases page.

## Use

Point your framework's JUnit reporter at a file, then hand flakehunt that path and your test command:

    flakehunt -n 20 -junit report.xml -- pytest --junitxml=report.xml

    flakehunt -n 20 -junit junit.xml -- npx jest --reporters=jest-junit

    flakehunt -n 20 -junit out.xml -- gotestsum --junitfile=out.xml

Everything after `--` is your test command. flakehunt runs it N times, parses the XML after each run, and prints a ranked summary.

    -n       number of runs (default 10)
    -junit   path or glob to the JUnit XML your command writes (required)
    -json    machine-readable output

Exit codes: `1` if any flaky test is found, `2` on an operational error, `0` otherwise. That makes it a usable CI gate, run it on a suite you suspect and fail the job if it finds flakiness.

## What it does and doesn't tell you

flakehunt reports flakiness it actually observes. If a test fails 1 run in 50 and you only run it 10 times, flakehunt may not catch it, and it can never *prove* a test is clean. More runs mean more confidence. Treat a clean result as "no flakiness seen in N runs," not "no flakiness exists."

A test that fails every run is reported as always-fail, not flaky, that's a real failure, not a flake.

## Notes

Your reporter should overwrite the same XML path each run (the default for the reporters above). flakehunt reads whatever matches `-junit` after each run as that run's result. The test command is run directly, not through a shell, if you need shell features, use `-- sh -c "..."`.
