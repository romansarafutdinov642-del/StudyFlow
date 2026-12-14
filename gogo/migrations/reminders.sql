CREATE TABLE tracked_tasks (
    task_id BIGINT PRIMARY KEY,
    status TEXT NOT NULL,
    deadline TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL
);

CREATE TABLE reminders (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    task_id BIGINT NOT NULL REFERENCES tracked_tasks(task_id),
    deadline TIMESTAMPTZ NOT NULL,
    message TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (task_id, deadline)
);
