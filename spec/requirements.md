# Requirements

## Goal

CId is a proxy for bazel build/test results for CI.

## API

1. CId should support both gRPC and REST API
2. CId should support defining one or several projects in the configuration,
   each project defines the following:
   - Project name
   - Source of truth source repository (main focus is git, but great if this
     can be plugable).
   - (Optional) configuration for accessing the remote execution API we should
     use for this project. If none provided, assume `.bazelrc` in the workspace
     already has everything.
3. Basic functionality is client asking us to run some bazel command against
   the remote executions. Call it `exec`. The request contains:
   - Project name
   - ID of the commit to checkout
   - List of commands to run, with every command consisting of:
     * build or test
     * list (possibly empty) of additional options
     * list of targets
4. `exec` response contain a list of entries, each being one of:
   - cached results, for every (project, commit, command) tripple that was already
     executed.
   - Running execution id for either a newly schedulled execution, or already running
     executions.
5. `cancel` should accept a list of execution ids and cancel all of them that are
    still running.
6. `poll` should accept a list of execution ids and returns a list of pairs
    (execution_id, results) for all finished executions listed in the request.
7. `wait` is a streaming RPC that accepts an execution id and sends the results
    in streamed fashion (this probably can't work with REST).
 