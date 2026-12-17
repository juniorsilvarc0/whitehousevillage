-- Inverso exato da `up`. LOSSY: todos os tokens emitidos somem, e todo agente
-- que os usava passa a receber 401 na requisição seguinte — é o efeito
-- desejado de um rollback desta funcionalidade, não um acidente.

DROP TABLE IF EXISTS api_tokens;
