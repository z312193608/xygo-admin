-- 1.5.3 AI 引擎配置，仅超级管理员。业务问答由模块独立鉴权。
INSERT INTO xy_admin_menu
    (parent_id, type, title, name, path, component, icon, perms, sort, remark, create_time, update_time)
SELECT p.id, 2, 'AI 引擎', 'AiEngine', 'ai', '/develop/ai/index', 'ri:robot-line',
       '["GET /admin/ai/config","POST /admin/ai/config/save","POST /admin/ai/probe"]',
       128, '超级管理员模型配置与工具调用测试', EXTRACT(EPOCH FROM NOW())::int, EXTRACT(EPOCH FROM NOW())::int
FROM xy_admin_menu p
WHERE p.type = 1 AND p.name = 'Develop'
  AND NOT EXISTS (SELECT 1 FROM xy_admin_menu m WHERE m.type = 2 AND m.name = 'AiEngine')
ORDER BY p.id LIMIT 1;
