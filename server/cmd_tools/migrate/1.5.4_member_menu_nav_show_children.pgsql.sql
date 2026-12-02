-- 已安装用户补齐会员菜单「顶栏展示子菜单」列。
-- 新安装脚本已包含该列；这里只给升级上来的旧库补列，重复执行无影响。
ALTER TABLE xy_member_menu
  ADD COLUMN IF NOT EXISTS nav_show_children smallint NOT NULL DEFAULT 0;
COMMENT ON COLUMN xy_member_menu.nav_show_children IS '顶栏展示子菜单：0否 1是（仅nav）';
