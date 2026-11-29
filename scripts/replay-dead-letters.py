#!/usr/bin/env python3
"""Replay a dead letter queue of the stack through the RabbitMQ management API.

It takes at most the messages the queue holds when it starts, and publishes
each of them again on the exchange and with the routing key it first had, read
in its x-death header. A message with no readable origin, or that the broker
cannot route, goes back to the dead letter queue.

Only the standard library is used. Usage:

  scripts/replay-dead-letters.py [--dry-run] [--api URL] [--vhost VHOST] QUEUE

  --api    management URL (default $RABBITMQ_API or http://localhost:15672)
  --user   (default $RABBITMQ_USER or guest), the password is $RABBITMQ_PASSWORD
  --dry-run  list the origins and change nothing
"""
import argparse
import base64
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request

BROKER_HEADERS = ("x-death", "x-first-death", "x-last-death", "x-delivery-count", "x-acquired-count")
ORIGIN_HEADER = "x-replay-origin"


class Api:
    def __init__(self, url, user, password, vhost):
        self.url = url.rstrip("/")
        self.vhost = urllib.parse.quote(vhost, safe="")
        token = base64.b64encode(f"{user}:{password}".encode()).decode()
        self.auth = "Basic " + token

    def call(self, method, path, body=None):
        data = None if body is None else json.dumps(body).encode()
        req = urllib.request.Request(self.url + path, data=data, method=method)
        req.add_header("Authorization", self.auth)
        req.add_header("Content-Type", "application/json")
        with urllib.request.urlopen(req) as res:
            return json.load(res)

    def queue_size(self, queue):
        # The statistics of the queue are a few seconds old: a peek is exact
        peek = self.get(queue, 1, remove=False)
        return len(peek) + peek[0]["message_count"] if peek else 0

    def get(self, queue, count, remove):
        mode = "ack_requeue_false" if remove else "ack_requeue_true"
        return self.call("POST", f"/api/queues/{self.vhost}/{urllib.parse.quote(queue, safe='')}/get",
                         {"count": count, "ackmode": mode, "encoding": "auto", "truncate": 5000000})

    def publish(self, exchange, routing_key, message):
        name = urllib.parse.quote(exchange or "amq.default", safe="")
        body = {"routing_key": routing_key, "payload": message["payload"],
                "payload_encoding": message["payload_encoding"], "properties": message["properties"]}
        return self.call("POST", f"/api/exchanges/{self.vhost}/{name}/publish", body)["routed"]


def origin_of(message):
    """The exchange and the routing key the message was first published with."""
    headers = message["properties"].get("headers") or {}
    if isinstance(headers.get(ORIGIN_HEADER), dict):
        found = headers[ORIGIN_HEADER]
        return found["exchange"], found["routing_key"]
    first_queue = headers.get("x-first-death-queue")
    first_exchange = headers.get("x-first-death-exchange")
    for death in headers.get("x-death") or []:
        keys = death.get("routing-keys") or []
        if death.get("queue") == first_queue and death.get("exchange") == first_exchange and keys:
            return death["exchange"], keys[0]
    return None


def replayable(message, origin):
    """The message as it is published again: without what the broker added."""
    properties = dict(message["properties"])
    headers = {k: v for k, v in (properties.get("headers") or {}).items()
               if not k.startswith(BROKER_HEADERS) and k != ORIGIN_HEADER}
    properties["headers"] = headers
    return {**message, "properties": properties}


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("queue")
    parser.add_argument("--api", default=os.environ.get("RABBITMQ_API", "http://localhost:15672"))
    parser.add_argument("--user", default=os.environ.get("RABBITMQ_USER", "guest"))
    parser.add_argument("--vhost", default="/")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()
    api = Api(args.api, args.user, os.environ.get("RABBITMQ_PASSWORD", "guest"), args.vhost)

    total = api.queue_size(args.queue)
    print(f"{args.queue}: {total} message(s) at the start")
    if args.dry_run:
        for message in api.get(args.queue, total, remove=False) if total else []:
            origin = origin_of(message)
            print("  would replay on %s with %s" % origin if origin else "  no readable origin, would stay")
        return 0

    replayed = kept = 0
    for _ in range(total):
        batch = api.get(args.queue, 1, remove=True)
        if not batch:
            break
        message = batch[0]
        origin = origin_of(message)
        if origin and api.publish(origin[0], origin[1], replayable(message, origin)):
            replayed += 1
            print(f"  replayed on {origin[0]} with {origin[1]}")
            continue
        # Back to the dead letter queue, keeping where it came from if known
        again = {**message, "properties": dict(message["properties"])}
        headers = dict(again["properties"].get("headers") or {})
        if origin:
            headers[ORIGIN_HEADER] = {"exchange": origin[0], "routing_key": origin[1]}
        again["properties"]["headers"] = headers
        if not api.publish("", args.queue, again):
            print("  CANNOT put the message back in the queue: %s" % json.dumps(message), file=sys.stderr)
            return 1
        kept += 1
        print("  kept: " + ("origin %s/%s not routable" % origin if origin else "no readable origin"))
    print(f"{replayed} replayed, {kept} kept; {args.queue} holds {api.queue_size(args.queue)} message(s)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
