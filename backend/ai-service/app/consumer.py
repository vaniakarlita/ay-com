import json
import logging
import threading
import time
import pika

log = logging.getLogger("ai.consumer")

EMBEDDING_QUEUE = "ai_embeddings"


def handle_embedding_event(body_bytes: bytes, repo, embedder) -> None:
    evt = json.loads(body_bytes.decode("utf-8"))
    ev_type = evt.get("type", "")
    thread_id = evt.get("thread_id", "")
    if not thread_id:
        return

    if ev_type == "thread.deleted":
        repo.delete_thread_embedding(thread_id)
        return

    if ev_type in ("thread.created", "thread.updated"):
        content = (evt.get("content") or "").strip()
        if not content:
            return
        vec = embedder.embed(content)
        repo.upsert_thread_embedding(
            thread_id=thread_id,
            author_id=evt.get("author_id", ""),
            community_id=evt.get("community_id", ""),
            content=content,
            embedding=vec,
        )


def start_consumer_thread(rabbitmq_url: str, repo, embedder) -> threading.Thread:
    def _run():
        while True:
            try:
                params = pika.URLParameters(rabbitmq_url)
                conn = pika.BlockingConnection(params)
                ch = conn.channel()
                ch.queue_declare(queue=EMBEDDING_QUEUE, durable=True)
                ch.basic_qos(prefetch_count=10)

                def _on_msg(channel, method, properties, body):
                    try:
                        handle_embedding_event(body, repo, embedder)
                        channel.basic_ack(delivery_tag=method.delivery_tag)
                    except Exception as exc:
                        log.warning("failed handling embedding event: %s", exc)
                        channel.basic_nack(delivery_tag=method.delivery_tag, requeue=False)

                ch.basic_consume(queue=EMBEDDING_QUEUE, on_message_callback=_on_msg)
                log.info("ai-service RabbitMQ consumer listening on %s", EMBEDDING_QUEUE)
                ch.start_consuming()
            except Exception as exc:
                log.warning("ai-service consumer disconnected (%s), retrying in 5s", exc)
                time.sleep(5)

    t = threading.Thread(target=_run, daemon=True)
    t.start()
    return t
