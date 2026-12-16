local key, now, cooldown = KEYS[1], tonumber(ARGV[1]), tonumber(ARGV[2])
-- Use one clock across replicas, even when requests arrive out of order.
if not now then
    local stamp = redis.call('TIME')
    now = stamp[1] * 1000000 + stamp[2]
end
if cooldown > 0 then
    local untilTime = redis.call('ZSCORE', key, 'blocked')
    if untilTime then
        if tonumber(untilTime) > now then return tonumber(untilTime) - now end
        redis.call('DEL', key)
    end
end

-- The limit-th newest hit is the one that must expire to open a slot.
local retry, retention = 0, 0
for i = 3, #ARGV, 2 do
    local limit, window = tonumber(ARGV[i]), tonumber(ARGV[i + 1])
    retention = math.max(retention, window)
    local hit = redis.call('ZRANGE', key, -limit, -limit, 'WITHSCORES')[2]
    if hit then retry = math.max(retry, tonumber(hit) + window - now) end
end

if retry > 0 then
    if cooldown == 0 then return retry end
    redis.call('DEL', key)
    redis.call('ZADD', key, now + cooldown, 'blocked')
    redis.call('PEXPIRE', key, cooldown / 1000)
    return cooldown
end

redis.call('ZREMRANGEBYSCORE', key, '-inf', now - retention)
-- A timestamp may repeat, and pruning removes all members of a score together.
local ordinal = redis.call('ZCOUNT', key, now, now)
redis.call('ZADD', key, now, string.format('%.0f:%d', now, ordinal))
redis.call('PEXPIRE', key, retention / 1000)
return 0
