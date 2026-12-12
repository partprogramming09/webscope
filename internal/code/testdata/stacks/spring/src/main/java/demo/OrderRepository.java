package demo;

import org.springframework.data.jpa.repository.JpaRepository;
import org.springframework.data.jpa.repository.Query;

public interface OrderRepository extends JpaRepository<Order, Long> {
    @Query(value = "select * from order_audit where order_id = ?1", nativeQuery = true)
    Object findAudit(Long id);
}
