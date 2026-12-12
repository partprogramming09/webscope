package demo;

import jakarta.persistence.*;

@Entity
public class OrderItem {
    @Id
    private Long id;
    private String sku;
}
