<?php
/**
 * Small Danadresse API client for PHP 8.1+ (curl extension, no Composer packages).
 *
 * Errors come in two shapes and DanadresseException reads both:
 *   DAWA-compatible paths: {"type","title","details","code"}          (RFC 7807 style)
 *   /api/v1 paths:         {"detail", "error": {"code","message","details"}}
 *
 * Retries: 429 rate_limit_per_minute / rate_limit_per_visitor (Retry-After 1-60 s)
 * and 502/503/504 are retried after Retry-After. 429 quota_exceeded is never
 * retried: a free account used its monthly quota plus the grace buffer, or a paid
 * account hit its budget cap. $e->details has resets_at, upgrade_url and reason.
 */

declare(strict_types=1);

final class DanadresseException extends RuntimeException
{
    public function __construct(
        public readonly int $status,
        public readonly ?string $errorCode,
        string $message,
        public readonly mixed $details = null,
        public readonly ?float $retryAfter = null,
    ) {
        parent::__construct(sprintf('%d %s: %s', $status, $errorCode ?? 'error', $message), $status);
    }

    /** @param array<string,string> $headers lower-cased header names */
    public static function fromResponse(int $status, string $body, array $headers): self
    {
        $code = null;
        $message = 'HTTP ' . $status;
        $details = null;
        $data = json_decode($body, true);
        if (is_array($data)) {
            if (isset($data['error']) && is_array($data['error'])) {          // /api/v1 shape
                $code = $data['error']['code'] ?? null;
                $message = $data['error']['message'] ?? $message;
                $details = $data['error']['details'] ?? null;
            } elseif (array_key_exists('type', $data) || array_key_exists('title', $data)) { // DAWA shape
                $code = $data['code'] ?? null;
                $message = $data['title'] ?? $message;
                $details = $data['details'] ?? null;
            } elseif (isset($data['detail'])) {
                $message = is_string($data['detail']) ? $data['detail'] : json_encode($data['detail']);
            }
        }
        $retryAfter = isset($headers['retry-after']) && is_numeric($headers['retry-after'])
            ? max(0.0, (float) $headers['retry-after'])
            : null;
        return new self($status, $code, (string) $message, $details, $retryAfter);
    }
}

final class DanadresseClient
{
    public const DEFAULT_BASE_URL = 'https://api.danadresse.dk';
    // Monthly limits (quota_exceeded, rate_limit_exceeded) are deliberately not here.
    private const RETRYABLE_429 = ['rate_limit_per_minute', 'rate_limit_per_visitor'];

    /** @var array<string,string> X-RateLimit-* (+ X-Quota-Grace/-Remaining) headers from the last response */
    public array $lastRateLimit = [];

    private string $baseUrl;

    public function __construct(
        private readonly string $apiKey,
        string $baseUrl = self::DEFAULT_BASE_URL,
        private readonly int $timeout = 10,
        private readonly int $maxRetries = 3,
    ) {
        if ($apiKey === '') {
            throw new InvalidArgumentException('apiKey is required');
        }
        $this->baseUrl = rtrim($baseUrl, '/');
    }

    public static function fromEnv(): self
    {
        $key = trim((string) getenv('DANADRESSE_API_KEY'));
        if ($key === '') {
            fwrite(STDERR, "DANADRESSE_API_KEY is not set. Create a key at https://danadresse.dk/dashboard/keys "
                . "and export it, e.g.\n  export DANADRESSE_API_KEY=dawa_test_...\n");
            exit(1);
        }
        $base = getenv('DANADRESSE_BASE_URL') ?: self::DEFAULT_BASE_URL;
        return new self($key, $base);
    }

    /** GET any endpoint. Null values are left out of the query string. */
    public function get(string $path, array $params = []): mixed
    {
        $params = array_filter($params, static fn ($v) => $v !== null);
        $url = $this->baseUrl . $path . ($params ? '?' . http_build_query($params) : '');

        for ($attempt = 0; ; $attempt++) {
            [$status, $body, $headers, $curlError] = $this->send($url);

            if ($curlError !== null) {                       // network error or timeout
                if ($attempt >= $this->maxRetries) {
                    throw new RuntimeException('Network error: ' . $curlError);
                }
                sleep(min(2 ** ($attempt + 1), 30));
                continue;
            }

            $this->lastRateLimit = array_filter(
                $headers,
                static fn ($k) => str_starts_with($k, 'x-ratelimit-') || str_starts_with($k, 'x-quota-'),
                ARRAY_FILTER_USE_KEY,
            );
            if ($status < 400) {
                return json_decode($body, true, 512, JSON_THROW_ON_ERROR);
            }

            $err = DanadresseException::fromResponse($status, $body, $headers);
            $retryable = $status === 429
                ? in_array($err->errorCode, self::RETRYABLE_429, true)      // never quota_exceeded
                : in_array($status, [502, 503, 504], true);
            if (!$retryable || $attempt >= $this->maxRetries) {
                throw $err;
            }
            usleep((int) ($this->waitSeconds($err, $headers, $attempt + 1) * 1_000_000));
        }
    }

    private function waitSeconds(DanadresseException $err, array $headers, int $attempt): float
    {
        if ($err->retryAfter !== null) {
            return min($err->retryAfter, 60.0);
        }
        $reset = $headers['x-ratelimit-minute-reset'] ?? null;
        if ($err->status === 429 && is_numeric($reset)) {
            return min(max(1.0, (float) $reset - time()), 60.0);
        }
        return (float) min(2 ** $attempt, 30);
    }

    /** @return array{0:int,1:string,2:array<string,string>,3:?string} */
    private function send(string $url): array
    {
        $headers = [];
        $ch = curl_init($url);
        curl_setopt_array($ch, [
            CURLOPT_RETURNTRANSFER => true,
            CURLOPT_TIMEOUT => $this->timeout,
            CURLOPT_HTTPHEADER => [
                'X-Api-Key: ' . $this->apiKey,
                'Accept: application/json',
                'User-Agent: danadresse-php-example/1.0',
            ],
            CURLOPT_HEADERFUNCTION => static function ($ch, string $line) use (&$headers): int {
                $parts = explode(':', $line, 2);
                if (count($parts) === 2) {
                    $headers[strtolower(trim($parts[0]))] = trim($parts[1]);
                }
                return strlen($line);
            },
        ]);
        $body = curl_exec($ch);
        $error = $body === false ? curl_error($ch) : null;
        $status = (int) curl_getinfo($ch, CURLINFO_RESPONSE_CODE);
        return [$status, $body === false ? '' : (string) $body, $headers, $error];
    }

    /** Suggestions for a partly typed address: [{type, tekst, forslagstekst, caretpos, data}]. */
    public function autocomplete(string $q, int $perSide = 10, ?string $type = null,
                                 ?string $postnr = null, ?string $kommunekode = null): array
    {
        return $this->get('/autocomplete', [
            'q' => $q, 'per_side' => $perSide, 'type' => $type,
            'postnr' => $postnr, 'kommunekode' => $kommunekode,
        ]);
    }

    /** One address (with floor/door) by its id. */
    public function getAdresse(string $id): array
    {
        return $this->get('/adresser/' . rawurlencode($id));
    }

    /**
     * Match free text. ["kategori" => "A"|"B"|"C", "resultater" => [[adresse, aktueladresse, vaskeresultat], ...]].
     * Category only at the top level (no score). A = exact, B = one safe match with small
     * spelling differences, C = uncertain: let the user pick.
     */
    public function datavask(string $betegnelse): array
    {
        return $this->get('/datavask/adresser', ['betegnelse' => $betegnelse]);
    }

    /** Nearest access address. x = longitude, y = latitude (WGS84) unless srid 25832. */
    public function reverse(float $x, float $y, ?int $srid = null): array
    {
        return $this->get('/adgangsadresser/reverse', ['x' => $x, 'y' => $y, 'srid' => $srid]);
    }

    /**
     * Every address matching $filters, page by page. There is no total-count header:
     * stop when a page has fewer rows than $perSide.
     *
     * @return Generator<int,array>
     */
    public function iterAdresser(array $filters = [], int $perSide = 100, ?int $maxPages = null): Generator
    {
        for ($side = 1; $maxPages === null || $side <= $maxPages; $side++) {
            $page = $this->get('/adresser', $filters + ['side' => $side, 'per_side' => $perSide]);
            yield from $page;
            if (count($page) < $perSide) {
                return;
            }
        }
    }
}
