## 2026-12-27, [Architecture] A batch of pointer commands applies its instances at once, 1 by default

- Decision: Stack applies up to `workers` instances of a `drive.pointer.batch` at once, and the items of one instance one by one, in the order of the batch. `workers` is a setting of the `stack.drive.pointers` queue in the RabbitMQ configuration, 1 when it is not set.
- Decided by: agent, to be confirmed by the cozy-stack maintainer who reviews the PR.
- Why: in a load test, a document shared with 100 people got its 100 pointers in 7.5 s with 8 workers instead of 16.8 s, and CouchDB used about 70 % more memory (850 MB to 1440 MB). A default of 1 keeps the current behaviour and memory on upgrade; a deployment raises it once its CouchDB is sized for that.
- Scope: `model/pointer` (`newCommandHandler`, `Handle`, `instanceKey`), the `workers` field of a RabbitMQ queue in the config. The items of one instance keep their order, since two items on the same pointer, or racing on a name in a folder, are only told apart by it. An instance that cannot be read for now (other than unknown) sends the batch back to the queue, as its domain might be an alias of another item's instance.
