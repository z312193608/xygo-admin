-- 已安装用户补齐会员菜单「顶栏展示子菜单」列。
-- 新安装脚本已包含该列；这里只给升级上来的旧库补列，重复执行无影响。

DELIMITER $$
DROP PROCEDURE IF EXISTS _add_col$$
CREATE PROCEDURE _add_col(IN p_tbl VARCHAR(64), IN p_col VARCHAR(64), IN p_def TEXT)
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = DATABASE() AND table_name = p_tbl AND column_name = p_col
    ) THEN
        SET @sql = CONCAT('ALTER TABLE `', p_tbl, '` ADD COLUMN `', p_col, '` ', p_def);
        PREPARE stmt FROM @sql;
        EXECUTE stmt;
        DEALLOCATE PREPARE stmt;
    END IF;
END$$
DELIMITER ;

CALL _add_col('xy_member_menu', 'nav_show_children', "tinyint NOT NULL DEFAULT 0 COMMENT '顶栏展示子菜单：0否 1是（仅nav）' AFTER `type`");

DROP PROCEDURE IF EXISTS _add_col;
