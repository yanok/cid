# High Level Design

CId should be implemented using micro services.

## Services

### API Service

1. Accepts and serves external requests.
2. We might need two API services: one for gRPC and another for REST.
3. For `exec` requests it checks the cache and retrieve already cached
   results. Others are sent to the message you, while the cache is updated.
4. `cancel` picks data from cache and sends `cancel` requests down to
   specific workers.
5. All other requests are pretty much returning data from the cache.

### Cache

1. Stores results for finished (project, commit, command) triples.
2. Another table stores mapping from (project, commit, command) to
   execution ids for active executions.
3. Finally, we need a map for recent execution ids, showing their
   state, and for active executions some additional info, like worker id
   and how to connect to the streaming output.
4. Implementation wise we want to support both redis and simply
   writing to a shared filesystem.

### Message Queue

1. API Service sends work that needs to be scheduled to the message queue.
2. Workers grab work from the queue.
3. Implementation wise we want to support both RabbitMQ and simply
   storing messages on a shared filesystem (API service atomically moves
   new messages to inbox to schedule, each worker tries to atomically move
   a message from inbox to its personal directory to grab).
4. It should be possible to configure a shared queue for all projects or
   separate queues for each project, such that each project can have an
   own pool of workers.

### Source service

1. Is responsible for cloning the source code of the projects from their
   sources of truth.
2. Must have the required credentials.
3. Provides a simply `fetch` API for workers: given a (project, commit)
   pair, this API ensure that specified commit exists in the local clone
   of the project.
4. Other than that, cloned repos are available for workers to clone
5. If there is more than one replica, they should know about each other
   and let others know about performed fetches, such that others can
   fetch directly. Probably via a gossip protocol.

### Workers

1. Workers get commands to run from the message queue.
2. They ask the source service to fetch the specific commit for specific
   project. And then clone (or fetch/checkout, if the repo is already there)
   the repo.
3. Then they update the execution id in the cache to point to themselves
   and run the actual command.
4. If a worker is dedicated to specific project and there is enough Remote
   Execution parameters for the project in the configuration, worker should
   have `bb-clientd` service running as proxy.

## Language

Implementation language is Go

## Deployment

Services will be deployed to a kubernetes cluster. We will need some example helm charts and configs.
