import http from "k6/http";
import { check } from "k6";

// ---- CONFIG ----

// prefix to isolate test runs
// you can override via CLI:  k6 run -e PREFIX=mytest load.js
const PREFIX = __ENV.PREFIX || "test2";

// random boundaries (inclusive)
const MIN_ID = __ENV.MIN_ID ? parseInt(__ENV.MIN_ID) : 1;
const MAX_ID = __ENV.MAX_ID ? parseInt(__ENV.MAX_ID) : 1000;

// load settings
export const options = {
    vus: 20,
    duration: "600s",
};

// ---- TEST ----

function randomInt(min, max) {
    return Math.floor(Math.random() * (max - min + 1)) + min;
}

export default function () {
    const id = randomInt(MIN_ID, MAX_ID);

    const username = `${PREFIX}_${id}`;

    const payload = JSON.stringify({
        username: username,
    });

    const params = {
        headers: {
            "Content-Type": "application/json",
        },
    };

    const res = http.post("http://localhost:8080/users", payload, params);

    check(res, {
        "status ok": (r) => r.status === 200 || r.status === 409,
    });
}