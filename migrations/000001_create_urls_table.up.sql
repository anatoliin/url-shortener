CREATE TABLE urls (
    id BIGSERIAL PRIMARY KEY,
    short_url VARCHAR(8) NOT NULL,
    CONSTRAINT urls_short_url_unique UNIQUE (short_url),
    url VARCHAR(2000) NOT NULL
);