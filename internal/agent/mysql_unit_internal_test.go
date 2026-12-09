package agent

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A dump's objects, as mariadb-dump and mysqldump write them (taken from
// MariaDB 12.3 and MySQL 8.4), with row data that looks like statements.
const sampleDump = "-- MariaDB dump\n" +
	"CREATE DATABASE /*!32312 IF NOT EXISTS*/ `shop` /*!40100 DEFAULT CHARACTER SET utf8mb4 */;\n" +
	"USE `shop`;\n" +
	"/*!50001 DROP VIEW IF EXISTS `big`*/;\n" +
	"/*!50001 CREATE VIEW `big` AS SELECT\n 1 AS `id` */;\n" +
	"CREATE TABLE `logs` (\n  `id` int(11) DEFAULT NULL\n) ENGINE=MyISAM DEFAULT CHARSET=utf8mb4;\n" +
	"INSERT INTO `logs` VALUES (1);\n" +
	"CREATE TABLE `orders` (\n  `id` int(11) NOT NULL,\n  PRIMARY KEY (`id`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;\n" +
	"INSERT INTO `orders` VALUES (1,'CREATE TABLE `x` (\\n) ENGINE=MyISAM'),(2,'USE `other`;');\n" +
	"DELIMITER ;;\n" +
	"/*!50003 CREATE*/ /*!50017 DEFINER=`root`@`localhost`*/ /*!50003 TRIGGER t1 BEFORE INSERT ON orders FOR EACH ROW SET NEW.id = NEW.id */;;\n" +
	"DELIMITER ;\n" +
	"DELIMITER ;;\n" +
	"/*!50003 CREATE*/ /*!50017 DEFINER=`root`@`localhost`*/ /*!50003 TRIGGER `t2` AFTER INSERT ON `orders` FOR EACH ROW BEGIN\n" +
	"CREATE TABLE `x` (id int);\n" +
	"END */;;\n" +
	"DELIMITER ;\n" +
	"DELIMITER ;;\n" +
	"/*!50106 SET @save_time_zone= @@TIME_ZONE */ ;;\n" +
	"/*!50106 DROP EVENT IF EXISTS `e1` */;;\n" +
	"/*!50106 CREATE*/ /*!50117 DEFINER=`root`@`localhost`*/ /*!50106 EVENT `e1` ON SCHEDULE EVERY 1 DAY DO BEGIN\n" +
	"CREATE TABLE `y` (id int)\n" +
	") ENGINE=MyISAM;\n" +
	"/*!50106 CREATE*/ /*!50117 DEFINER=`root`@`localhost`*/ /*!50106 EVENT `not_one` ON SCHEDULE EVERY 1 DAY DO SELECT 1;\n" +
	"END */ ;;\n" +
	"/*!50106 SET TIME_ZONE= @save_time_zone */ ;;\n" +
	"DELIMITER ;\n" +
	"DELIMITER ;;\n" +
	"CREATE DEFINER=`root`@`localhost` FUNCTION `f1`() RETURNS int(11)\n" +
	"RETURN 1 ;;\n" +
	"DELIMITER ;\n" +
	"DELIMITER ;;\n" +
	"CREATE DEFINER=`app`@`%` PROCEDURE `p1`()\n" +
	"BEGIN\n" +
	"CREATE TABLE `z` (id int) ENGINE=MyISAM;\n" +
	"CREATE DEFINER=`app`@`%` PROCEDURE `not_one`() SELECT 1;\n" +
	"DELIMITER ;\n" +
	"END ;;\n" +
	"DELIMITER ;\n" +
	"CREATE DATABASE /*!32312 IF NOT EXISTS*/ `extra`;\n" +
	"USE `extra`;\n" +
	"CREATE TABLE `notes` (\n  `s` text\n) ENGINE=Aria;\n" +
	"USE `shop`;\n" +
	"/*!50001 CREATE ALGORITHM=UNDEFINED */\n" +
	"/*!50001 VIEW `big` AS select 1 AS `id` */;\n" +
	"-- Dump completed on 2026-12-06 11:48:23\n"

func TestDumpCounter(t *testing.T) {
	// Fed in pieces of every size, as a stream comes.
	for _, size := range []int{1, 7, 64, len(sampleDump)} {
		c := newDumpCounter()
		for i := 0; i < len(sampleDump); i += size {
			_, _ = c.Write([]byte(sampleDump[i:min(i+size, len(sampleDump))]))
		}
		got := c.saved()
		want := []proto.DBObjects{
			{Database: "shop", Tables: 2, Views: 1, Procedures: 1, Functions: 1, Triggers: 2, Events: 1, NotTransactional: []string{"logs"}},
			{Database: "extra", Tables: 1, NotTransactional: []string{"notes"}},
		}
		if !c.complete || got.Tables != 3 || fmt.Sprint(got.Objects) != fmt.Sprint(want) {
			t.Fatalf("pieces of %d: %+v complete=%v", size, got, c.complete)
		}
	}
	// A dump cut short is not complete.
	c := newDumpCounter()
	_, _ = c.Write([]byte(sampleDump[:len(sampleDump)-50]))
	if c.complete {
		t.Fatal("a cut dump is complete")
	}
	// A very long line costs only its start.
	c = newDumpCounter()
	_, _ = c.Write([]byte("USE `a`;\nINSERT INTO t VALUES ('" + strings.Repeat("x", 5<<20) + "');\nCREATE TABLE `b` (\n) ENGINE=InnoDB;\n"))
	if len(c.head) > dumpHead || c.saved().Tables != 1 {
		t.Fatalf("head %d, saved %+v", len(c.head), c.saved())
	}
}

func TestMySQLUserSQL(t *testing.T) {
	mk := mysqlUserSQL(proto.DBUserMake, "shop_web", "Pw1234567890abcdef", "utf8mb4_unicode_ci", []string{"shop_web", "my-db"}, false)
	for _, want := range []string{
		"CREATE USER 'shop_web'@'%' IDENTIFIED BY 'Pw1234567890abcdef';\n",
		"CREATE DATABASE `shop_web` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;",
		// "_" is a wildcard in a grant's database name: written \_.
		"GRANT ALL PRIVILEGES ON `shop\\_web`.* TO 'shop_web'@'%';",
		"GRANT ALL PRIVILEGES ON `my-db`.* TO 'shop_web'@'%';",
	} {
		if !strings.Contains(mk, want) {
			t.Errorf("make is missing %q:\n%s", want, mk)
		}
	}
	// CREATE USER first: a taken name makes nothing.
	if strings.Index(mk, "CREATE USER") > strings.Index(mk, "CREATE DATABASE") {
		t.Errorf("make makes the database before the user:\n%s", mk)
	}
	// Kept databases (a revive) are granted as they are.
	if kept := mysqlUserSQL(proto.DBUserMake, "shop_web", "Pw1234567890abcdef", "utf8mb4_unicode_ci", []string{"shop_web"}, true); !strings.Contains(kept, "CREATE DATABASE IF NOT EXISTS `shop_web`") {
		t.Errorf("a make on kept databases:\n%s", kept)
	}
	ensure := mysqlUserSQL(proto.DBUserEnsure, "shop_web", "Pw1234567890abcdef", "utf8mb4_0900_ai_ci", []string{"shop_web"}, false)
	if !strings.Contains(ensure, "CREATE USER IF NOT EXISTS 'shop_web'@'%'") || !strings.Contains(ensure, "ALTER USER 'shop_web'@'%' IDENTIFIED BY 'Pw1234567890abcdef' ACCOUNT UNLOCK;") {
		t.Errorf("ensure:\n%s", ensure)
	}
}

func TestMySQLProofAndWords(t *testing.T) {
	if !mysqlProofOK("shop_web@%\tshop_web", "shop_web", "shop_web") || mysqlProofOK("root@localhost\tshop_web", "shop_web", "shop_web") ||
		mysqlProofOK("shop_web@%\tother", "shop_web", "shop_web") {
		t.Fatal("mysqlProofOK")
	}
	for out, want := range map[string]string{
		"ERROR 1045 (28000): Access denied for user 'shop_web'@'10.0.0.5' (using password: YES)": "did not accept",
		"ERROR 1044 (42000): Access denied for user 'shop_web'@'%' to database 'x'":              "may not use its database",
		"ERROR 1049 (42000): Unknown database 'x'":                                               "was not found",
		"ERROR 2005 (HY000): Unknown server host 'shopdb' (-2)":                                  "name was not found",
		"ERROR 2002 (HY000): Can't connect to server on 'shopdb' (115)":                          "did not answer",
	} {
		if got := mysqlSignInWords(out); !strings.Contains(got, want) || !strings.HasSuffix(got, "("+out+")") {
			t.Errorf("%q = %q", out, got)
		}
	}
	if got := mysqlError("ERROR 1396 (HY000) at line 1: Operation CREATE USER failed for 'x'@'%'", nil); got != "Operation CREATE USER failed for 'x'@'%'" {
		t.Errorf("mysqlError = %q", got)
	}
	if !mysqlTaken("ERROR 1396 (HY000) at line 1: Operation CREATE USER failed") || mysqlTaken("ERROR 1045") {
		t.Error("mysqlTaken")
	}
}

func TestRestoreNeed(t *testing.T) {
	if restoreNeed(100, "postgres") != 400 || restoreNeed(100, "mariadb") != 300 || restoreNeed(100, "mysql") != 300 || restoreNeed(100, "") != 120 {
		t.Fatal("restoreNeed")
	}
}

func TestMySQLGrantsWithin(t *testing.T) {
	dbs := []string{"shop_web", "extra"}
	for _, c := range []struct {
		out  string
		want bool
	}{
		// MySQL, then MariaDB.
		{"GRANT USAGE ON *.* TO `shop_web`@`%`\nGRANT ALL PRIVILEGES ON `shop\\_web`.* TO `shop_web`@`%`\n", true},
		{"GRANT USAGE ON *.* TO 'shop_web'@'%'\nGRANT ALL PRIVILEGES ON `extra`.* TO 'shop_web'@'%'\n", true},
		{"GRANT USAGE ON *.* TO `shop_web`@`%`\nGRANT SELECT ON `other`.* TO `shop_web`@`%`\n", false},
		{"GRANT USAGE ON *.* TO 'shop_web'@'%' IDENTIFIED BY PASSWORD '*ABCD'\nGRANT ALL PRIVILEGES ON `extra`.* TO 'shop_web'@'%'\n", true},
		{"GRANT ALL PRIVILEGES ON *.* TO 'shop_web'@'%'\n", false},
		{"GRANT ALL PRIVILEGES ON *.* TO 'shop_web'@'%' IDENTIFIED BY PASSWORD '*ABCD'\n", false},
		{"GRANT ALL PRIVILEGES ON `shop\\_web`.* TO `shop_web`@`%` WITH GRANT OPTION\n", false},
	} {
		if got := mysqlGrantsWithin(c.out, "shop_web", dbs); got != c.want {
			t.Errorf("%q = %v, want %v", c.out, got, c.want)
		}
	}
}

// #1463 item 2: batch output escapes backslash, tab, newline and NUL; a
// name read back is the server's own name.
func TestMySQLUnescape(t *testing.T) {
	for in, want := range map[string]string{
		`plain`:      "plain",
		`a\\b`:       `a\b`,
		`tab\there`:  "tab\there",
		`line\nnext`: "line\nnext",
		`nul\0x`:     "nul\x00x",
		`end\`:       `end\`,
	} {
		if got := mysqlUnescape(in); got != want {
			t.Errorf("mysqlUnescape(%q) = %q, want %q", in, got, want)
		}
	}
}
